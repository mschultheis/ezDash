package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/metrics"
)

const (
	methodOIDC = "oidc"

	// OIDCLoginPath starts the OIDC sign-in; config.OIDCCallbackPath ends it.
	OIDCLoginPath = "/api/auth/oidc/login"

	oidcStateCookie = "ezdash_oidc"
	// oidcHintCookie keeps the raw ID token for RP-initiated logout
	// (id_token_hint); it is only sent to the logout endpoint.
	oidcHintCookie = "ezdash_oidc_hint"
	logoutPath     = "/api/auth/logout"
	oidcStateTTL   = 10 * time.Minute
	// oidcRetryAfter is how long a failed discovery is remembered, so a
	// flood of login requests cannot make ezDash hammer an unreachable IdP.
	oidcRetryAfter = 10 * time.Second
	oidcTimeout    = 10 * time.Second
	maxOIDCGroups  = 256
	maxClaimLen    = 256
)

// oidcProvider is the discovered provider for one issuer/client pair.
type oidcProvider struct {
	key        string
	provider   *oidc.Provider
	endSession string
}

// oidcState is the payload of the short-lived state cookie that ties the
// callback to the browser that started the sign-in.
type oidcState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Redirect string `json:"r"`
	Exp      int64  `json:"exp"`
}

func (s *Service) client() *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}
	return &http.Client{Timeout: oidcTimeout}
}

// oidcEnabled reports whether OIDC sign-in is configured.
func (s *Service) oidcEnabled() (*config.OIDCAuth, bool) {
	cfg := s.config()
	if cfg == nil || cfg.OIDC == nil {
		return nil, false
	}
	return cfg.OIDC, true
}

// provider returns the discovered provider for o, discovering it on first
// use and again after the issuer or client changes.
func (s *Service) provider(o *config.OIDCAuth) (*oidcProvider, error) {
	key := o.Issuer + "\x00" + o.ClientID
	s.oidcMu.Lock()
	defer s.oidcMu.Unlock()
	if s.oidcProv != nil && s.oidcProv.key == key {
		return s.oidcProv, nil
	}
	if s.oidcErr != nil && s.oidcErrKey == key && s.now().Sub(s.oidcErrAt) < oidcRetryAfter {
		return nil, s.oidcErr
	}
	// Not the request context: the provider keeps the context for later
	// key set fetches. The client's timeout bounds every request.
	p, err := oidc.NewProvider(oidc.ClientContext(context.Background(), s.client()), o.Issuer)
	if err != nil {
		s.oidcErr, s.oidcErrKey, s.oidcErrAt = err, key, s.now()
		return nil, err
	}
	var meta struct {
		EndSession string `json:"end_session_endpoint"`
	}
	_ = p.Claims(&meta)
	s.oidcProv = &oidcProvider{key: key, provider: p, endSession: meta.EndSession}
	s.oidcErr = nil
	return s.oidcProv, nil
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// signOIDC returns the HMAC of a session payload issued by OIDC sign-in. It
// binds issuer and client ID, so changing either signs everyone out, and is
// domain-separated from the built-in login signature.
func (s *Service) signOIDC(payload string, o *config.OIDCAuth) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte("oidc-session\x00" + payload + "\x00" + o.Issuer + "\x00" + o.ClientID))
	return m.Sum(nil)
}

func (s *Service) signState(payload string) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte("oidc-state\x00" + payload))
	return m.Sum(nil)
}

// redirectURL returns the configured callback URL, or derives one from the
// request (the provider only accepts registered URLs, so a forged Host
// header cannot send the code elsewhere).
func redirectURL(o *config.OIDCAuth, r *http.Request) string {
	if o.RedirectURL != "" {
		return o.RedirectURL
	}
	scheme := "http"
	if secureRequest(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host + config.OIDCCallbackPath
}

// basePath is where the browser goes after sign-in or sign-out: the path the
// callback URL is mounted under, "/" by default.
func basePath(redirect string) string {
	u, err := url.Parse(redirect)
	if err != nil {
		return "/"
	}
	p := strings.TrimSuffix(u.Path, config.OIDCCallbackPath)
	// Only a plain absolute path: "//host" and "/\host" are protocol-relative
	// URLs in browsers, and backslashes have no business in a base path.
	if p == "" || p[0] != '/' || (len(p) > 1 && (p[1] == '/' || p[1] == '\\')) || strings.ContainsRune(p, '\\') {
		return "/"
	}
	return strings.TrimSuffix(p, "/") + "/"
}

func (s *Service) oauthConfig(o *config.OIDCAuth, p *oidcProvider, redirect string) (*oauth2.Config, error) {
	secret := ""
	if o.ClientSecret != "" {
		v, err := s.res.Expand(o.ClientSecret)
		if err != nil || v == "" {
			return nil, errors.New("client secret unavailable")
		}
		secret = v
	}
	return &oauth2.Config{
		ClientID:     o.ClientID,
		ClientSecret: secret,
		Endpoint:     p.provider.Endpoint(),
		RedirectURL:  redirect,
		Scopes:       o.Scopes,
	}, nil
}

// oidcPage answers a browser navigation with a small HTML page (the OIDC
// endpoints are visited directly, not fetched by the app).
func oidcPage(w http.ResponseWriter, code int, msg, back string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.WriteHeader(code)
	fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>Sign-in failed</title><p>%s</p><p><a href=\"%s\">Back to the dashboard</a></p>\n",
		html.EscapeString(msg), html.EscapeString(back))
}

// OIDCLoginHandler serves GET /api/auth/oidc/login: it stores state, nonce
// and PKCE verifier in a short-lived signed cookie and redirects to the
// provider's authorization endpoint. 404 if OIDC is not configured.
func (s *Service) OIDCLoginHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o, ok := s.oidcEnabled()
		if !ok {
			writeError(w, http.StatusNotFound, "oidc not configured")
			return
		}
		redirect := redirectURL(o, r)
		back := basePath(redirect)
		p, err := s.provider(o)
		if err != nil {
			oidcPage(w, http.StatusBadGateway, "The identity provider is unreachable.", back)
			return
		}
		conf, err := s.oauthConfig(o, p, redirect)
		if err != nil {
			oidcPage(w, http.StatusInternalServerError, "OIDC sign-in is misconfigured.", back)
			return
		}
		state, err1 := randomToken()
		nonce, err2 := randomToken()
		if err1 != nil || err2 != nil {
			oidcPage(w, http.StatusInternalServerError, "Sign-in failed.", back)
			return
		}
		verifier := oauth2.GenerateVerifier()
		raw, err := json.Marshal(oidcState{State: state, Nonce: nonce, Verifier: verifier, Redirect: redirect,
			Exp: s.now().Add(oidcStateTTL).Unix()})
		if err != nil {
			oidcPage(w, http.StatusInternalServerError, "Sign-in failed.", back)
			return
		}
		payload := base64.RawURLEncoding.EncodeToString(raw)
		http.SetCookie(w, &http.Cookie{
			Name:     oidcStateCookie,
			Value:    payload + "." + base64.RawURLEncoding.EncodeToString(s.signState(payload)),
			Path:     "/api/auth/oidc/",
			MaxAge:   int(oidcStateTTL / time.Second),
			HttpOnly: true,
			Secure:   secureRequest(r) || strings.HasPrefix(redirect, "https://"),
			SameSite: http.SameSiteLaxMode, // sent on the provider's top-level redirect back
		})
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, conf.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), http.StatusFound)
	})
}

// readState returns the verified, unexpired state cookie.
func (s *Service) readState(r *http.Request) (oidcState, bool) {
	c, err := r.Cookie(oidcStateCookie)
	if err != nil || len(c.Value) > maxCookieLen {
		return oidcState{}, false
	}
	payload, sigText, ok := strings.Cut(c.Value, ".")
	if !ok {
		return oidcState{}, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigText)
	if err != nil || !hmac.Equal(sig, s.signState(payload)) {
		return oidcState{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return oidcState{}, false
	}
	var st oidcState
	if json.Unmarshal(raw, &st) != nil || st.State == "" || st.Nonce == "" || st.Verifier == "" || s.now().Unix() >= st.Exp {
		return oidcState{}, false
	}
	return st, true
}

func clearState(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     oidcStateCookie,
		Value:    "",
		Path:     "/api/auth/oidc/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// OIDCCallbackHandler serves GET /api/auth/oidc/callback: it checks state,
// exchanges the code (with the PKCE verifier), verifies the ID token
// (signature via JWKS, iss, aud, exp, nonce) and issues the session cookie.
func (s *Service) OIDCCallbackHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o, ok := s.oidcEnabled()
		if !ok {
			writeError(w, http.StatusNotFound, "oidc not configured")
			return
		}
		st, ok := s.readState(r)
		clearState(w, r)
		back := basePath(redirectURL(o, r))
		if ok {
			back = basePath(st.Redirect)
		}
		q := r.URL.Query()
		if e := q.Get("error"); e != "" {
			metrics.LoginFailures.Inc("oidc_denied")
			oidcPage(w, http.StatusUnauthorized, "The identity provider refused the sign-in ("+truncate(e, 64)+").", back)
			return
		}
		got := q.Get("state")
		if !ok || got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(st.State)) != 1 {
			metrics.LoginFailures.Inc("oidc_invalid_state")
			oidcPage(w, http.StatusBadRequest, "The sign-in expired or was started in another browser. Please try again.", back)
			return
		}
		code := q.Get("code")
		if code == "" {
			oidcPage(w, http.StatusBadRequest, "The identity provider sent no authorization code.", back)
			return
		}
		ip := s.ClientIP(r)
		if allowed, retry := s.lim.allow(ip); !allowed {
			metrics.LoginFailures.Inc("rate_limited")
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(retry.Seconds())))))
			oidcPage(w, http.StatusTooManyRequests, "Too many sign-in attempts. Please wait and try again.", back)
			return
		}
		user, groups, rawID, err := s.completeOIDC(r.Context(), o, st, code)
		if err != nil {
			metrics.LoginFailures.Inc("oidc_invalid_token")
			oidcPage(w, http.StatusUnauthorized, "Sign-in failed: "+err.Error()+".", back)
			return
		}
		s.lim.succeed(ip)
		nonce, err := randomToken()
		if err != nil {
			oidcPage(w, http.StatusInternalServerError, "Sign-in failed.", back)
			return
		}
		cfg := s.config()
		if cfg == nil || cfg.OIDC == nil {
			oidcPage(w, http.StatusInternalServerError, "Sign-in failed.", back)
			return
		}
		secure := secureRequest(r) || strings.HasPrefix(st.Redirect, "https://")
		if !s.issueOIDC(w, cfg, user, groups, nonce, secure) {
			oidcPage(w, http.StatusInternalServerError, "Sign-in failed: the session would be too large.", back)
			return
		}
		if cfg.OIDC.ProviderLogout && len(rawID) <= maxCookieLen {
			http.SetCookie(w, &http.Cookie{
				Name:     oidcHintCookie,
				Value:    rawID,
				Path:     logoutPath,
				MaxAge:   int(cfg.OIDC.Session / time.Second),
				HttpOnly: true,
				Secure:   secure,
				SameSite: http.SameSiteStrictMode, // only the app's own logout request
			})
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, back, http.StatusFound)
	})
}

// completeOIDC exchanges code and returns the verified identity. Its errors
// are shown to the user and therefore never contain tokens or secrets.
// The raw ID token is returned for a later id_token_hint.
func (s *Service) completeOIDC(ctx context.Context, o *config.OIDCAuth, st oidcState, code string) (user string, groups []string, rawID string, err error) {
	p, err := s.provider(o)
	if err != nil {
		return "", nil, "", errors.New("identity provider unreachable")
	}
	conf, err := s.oauthConfig(o, p, st.Redirect)
	if err != nil {
		return "", nil, "", errors.New("client secret unavailable")
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(ctx, s.client()), oidcTimeout)
	defer cancel()
	tok, err := conf.Exchange(ctx, code, oauth2.VerifierOption(st.Verifier))
	if err != nil {
		return "", nil, "", errors.New("code exchange rejected")
	}
	rawID, _ = tok.Extra("id_token").(string)
	if rawID == "" {
		return "", nil, "", errors.New("no ID token returned")
	}
	idt, err := p.provider.VerifierContext(ctx, &oidc.Config{ClientID: o.ClientID, Now: s.now}).Verify(ctx, rawID)
	if err != nil {
		return "", nil, "", errors.New("invalid ID token")
	}
	if subtle.ConstantTimeCompare([]byte(idt.Nonce), []byte(st.Nonce)) != 1 {
		return "", nil, "", errors.New("ID token nonce mismatch")
	}
	var cl map[string]any
	if err := idt.Claims(&cl); err != nil {
		return "", nil, "", errors.New("unreadable ID token claims")
	}
	_, hasUser := lookupClaim(cl, o.UsernameClaim)
	_, hasGroups := lookupClaim(cl, o.GroupsClaim)
	// Some providers (e.g. Authelia by default) put profile and group claims
	// only into the userinfo response: merge what the ID token lacks.
	if (!hasUser || !hasGroups) && p.provider.UserInfoEndpoint() != "" {
		if ui, err := p.provider.UserInfo(ctx, oauth2.StaticTokenSource(tok)); err == nil && ui.Subject == idt.Subject {
			var extra map[string]any
			if ui.Claims(&extra) == nil {
				for k, v := range extra {
					if _, exists := cl[k]; !exists {
						cl[k] = v
					}
				}
			}
		}
	}
	userVal, _ := lookupClaim(cl, o.UsernameClaim)
	user, _ = userVal.(string)
	user = strings.TrimSpace(user)
	if user == "" || len(user) > maxClaimLen {
		return "", nil, "", fmt.Errorf("claim %q missing or invalid", truncate(o.UsernameClaim, 64))
	}
	gv, _ := lookupClaim(cl, o.GroupsClaim)
	return user, groupList(gv), rawID, nil
}

// lookupClaim returns claim name, first as a top-level key, then as a
// dot-separated path into nested objects (e.g. realm_access.roles).
func lookupClaim(cl map[string]any, name string) (any, bool) {
	if v, ok := cl[name]; ok {
		return v, true
	}
	var cur any = cl
	for part := range strings.SplitSeq(name, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = m[part]; !ok {
			return nil, false
		}
	}
	return cur, true
}

// groupList accepts a JSON array of strings or a single (comma-separated)
// string. Empty, oversized and excess entries are dropped.
func groupList(v any) []string {
	var in []string
	switch t := v.(type) {
	case string:
		in = strings.Split(t, ",")
	case []any:
		for _, x := range t {
			if s, ok := x.(string); ok {
				in = append(in, s)
			}
		}
	}
	var out []string
	for _, g := range in {
		if g = strings.TrimSpace(g); g != "" && len(g) <= maxClaimLen && len(out) < maxOIDCGroups {
			out = append(out, g)
		}
	}
	return out
}

// looksLikeJWT reports whether v has the shape of a compact JWS.
func looksLikeJWT(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) != 3 || len(v) > maxCookieLen {
		return false
	}
	for _, p := range parts {
		if p == "" || strings.Trim(p, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return false
		}
	}
	return true
}

// clearHint deletes the id_token_hint cookie.
func clearHint(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     oidcHintCookie,
		Value:    "",
		Path:     logoutPath,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteStrictMode,
	})
}

func truncate(v string, n int) string {
	if len(v) <= n {
		return v
	}
	return v[:n] + "…"
}

// issueOIDC sets the session cookie for an OIDC identity. If all groups do
// not fit into a cookie, only those named in auth.editors.groups are kept
// (the only ones that matter for the role). It reports false if even that
// is too large.
func (s *Service) issueOIDC(w http.ResponseWriter, cfg *config.AuthConfig, user string, groups []string, nonce string, secure bool) bool {
	value, ok := s.oidcCookieValue(cfg, user, groups, nonce, secure)
	if !ok {
		var keep []string
		for _, g := range groups {
			if slices.Contains(cfg.Editors.Groups, g) {
				keep = append(keep, g)
			}
		}
		if value, ok = s.oidcCookieValue(cfg, user, keep, nonce, secure); !ok {
			return false
		}
	}
	life := cfg.OIDC.Session
	now := s.now()
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   int(life / time.Second),
		Expires:  now.Add(life),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	return true
}

func (s *Service) oidcCookieValue(cfg *config.AuthConfig, user string, groups []string, nonce string, secure bool) (string, bool) {
	now := s.now()
	raw, err := json.Marshal(claims{U: user, M: methodOIDC, G: groups, Exp: now.Add(cfg.OIDC.Session).Unix(),
		Iat: now.Unix(), N: nonce, S: secure})
	if err != nil {
		return "", false
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	v := payload + "." + base64.RawURLEncoding.EncodeToString(s.signOIDC(payload, cfg.OIDC))
	return v, len(v) <= maxCookieLen
}

// endSessionURL returns where the browser goes after an OIDC principal signs
// out when auth.oidc.provider_logout is on (RP-initiated logout), or "".
func (s *Service) endSessionURL(r *http.Request, p Principal) string {
	o, ok := s.oidcEnabled()
	if !ok || p.Method != methodOIDC || !o.ProviderLogout {
		return ""
	}
	prov, err := s.provider(o)
	if err != nil || prov.endSession == "" {
		return ""
	}
	u, err := url.Parse(prov.endSession)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	q := u.Query()
	q.Set("client_id", o.ClientID)
	hint := ""
	if c, err := r.Cookie(oidcHintCookie); err == nil && looksLikeJWT(c.Value) {
		hint = c.Value
		q.Set("id_token_hint", hint)
	}
	post := o.PostLogoutRedirectURL
	if post == "" {
		ru, err := url.Parse(redirectURL(o, r))
		if err == nil {
			post = ru.Scheme + "://" + ru.Host + basePath(ru.String())
		}
	}
	// Providers may refuse post_logout_redirect_uri without id_token_hint
	// (authentik does, following the OIDC certification rules); without a
	// hint the provider shows its own signed-out page instead.
	if post != "" && hint != "" {
		q.Set("post_logout_redirect_uri", post)
	}
	u.RawQuery = q.Encode()
	return u.String()
}
