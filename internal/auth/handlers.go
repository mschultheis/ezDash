package auth

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.com/mschultheis/ezdash/internal/metrics"
)

type ctxKey struct{}

// FromContext returns the principal stored by Require, or the zero
// Principal (RoleNone) if there is none.
func FromContext(ctx context.Context) Principal {
	p, _ := ctx.Value(ctxKey{}).(Principal)
	return p
}

var roleRank = map[Role]int{RoleViewer: 1, RoleEditor: 2}

func writeJSON(w http.ResponseWriter, code int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "encoding error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_, _ = w.Write(b)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// writeGuardError answers a failed Guard.
func writeGuardError(w http.ResponseWriter, err error) {
	var ge *GuardError
	if errors.As(err, &ge) {
		writeError(w, ge.Status, ge.Msg)
		return
	}
	writeError(w, http.StatusForbidden, "forbidden")
}

// Require serves next only to principals with at least role min: anonymous
// callers get 401, authenticated ones with a lower role 403. Requests other
// than GET/HEAD must also pass Guard and carry the principal's CSRF token.
// The principal is available to next via FromContext.
func (s *Service) Require(min Role, next http.Handler) http.Handler {
	need := max(roleRank[min], roleRank[RoleViewer])
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := s.Identify(r)
		if p.Role == RoleNone {
			writeError(w, http.StatusUnauthorized, "login required")
			return
		}
		if roleRank[p.Role] < need {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		if !safeMethod(r.Method) {
			if err := Guard(r); err != nil {
				writeGuardError(w, err)
				return
			}
			if !s.CheckCSRF(r, p) {
				writeError(w, http.StatusForbidden, "invalid csrf token")
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, p)))
	})
}

// meBody is the body of GET /api/auth/me.
type meBody struct {
	User           string `json:"user"`
	Role           string `json:"role"`
	Method         string `json:"method"`
	CSRF           string `json:"csrf"`
	AuthConfigured bool   `json:"authConfigured"`
	LoginEnabled   bool   `json:"loginEnabled"`
	OIDCEnabled    bool   `json:"oidcEnabled"`
	OIDCLabel      string `json:"oidcLabel,omitempty"`
}

// loginEnabled reports whether the built-in login is configured.
func (s *Service) loginEnabled() bool {
	cfg := s.config()
	return cfg != nil && cfg.Login != nil
}

// MeHandler serves GET /api/auth/me: who the caller is, the CSRF token for
// later changes, and which sign-in methods exist. It renews login sessions
// that are past half their lifetime.
func (s *Service) MeHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := s.Identify(r)
		s.MaybeRenew(w, r, p)
		role := string(p.Role)
		if p.Role == RoleNone {
			role = "none"
		}
		o, oidcOK := s.oidcEnabled()
		label := ""
		if oidcOK {
			label = o.ButtonLabel
		}
		writeJSON(w, http.StatusOK, meBody{
			User:           p.User,
			Role:           role,
			Method:         p.Method,
			CSRF:           s.CSRFToken(p),
			AuthConfigured: s.Configured(),
			LoginEnabled:   s.loginEnabled(),
			OIDCEnabled:    oidcOK,
			OIDCLabel:      label,
		})
	})
}

// LoginHandler serves POST /api/auth/login with body {username, password}:
// 204 and a session cookie on success, 401 on wrong credentials, 429 when
// rate limited, 404 if the built-in login is not configured.
func (s *Service) LoginHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := Guard(r); err != nil {
			writeGuardError(w, err)
			return
		}
		if !s.loginEnabled() {
			writeError(w, http.StatusNotFound, "login not configured")
			return
		}
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
				return
			}
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		ip := s.ClientIP(r)
		if ok, retry := s.lim.allow(ip); !ok {
			metrics.LoginFailures.Inc("rate_limited")
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(retry.Seconds())))))
			writeError(w, http.StatusTooManyRequests, "too many login attempts")
			return
		}
		if !s.CheckPassword(body.Username, body.Password) {
			metrics.LoginFailures.Inc("invalid_credentials")
			writeError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		s.lim.succeed(ip)
		s.IssueCookie(w, r, body.Username)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	})
}

// LogoutHandler serves POST /api/auth/logout: deletes the session cookie
// and the kiosk cookie. It needs an authenticated caller and the
// CSRF token. It answers 204, or 200 with {"redirect": url} when an OIDC
// session should also end at the provider (auth.oidc.provider_logout).
func (s *Service) LogoutHandler() http.Handler {
	return s.Require(RoleViewer, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Always both: a session cookie hides a kiosk cookie of the same
		// browser, which would otherwise sign it in again after logout.
		s.ClearCookie(w, r)
		s.ClearKioskCookie(w, r)
		u := s.endSessionURL(r, FromContext(r.Context()))
		if _, err := r.Cookie(oidcHintCookie); err == nil {
			clearHint(w, r)
		}
		if u != "" {
			writeJSON(w, http.StatusOK, map[string]string{"redirect": u})
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	}))
}
