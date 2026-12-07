package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/mschultheis/ezdash/internal/auth"
)

// redactedConfigError replaces config load errors for anonymous callers once
// a sign-in method is configured.
const redactedConfigError = "configuration invalid – see server log"

// WithAuth enables access control: the auth endpoints, the login gate in
// front of every data route and CSRF protection for changes.
func WithAuth(a *auth.Service) Option {
	return func(s *Server) {
		if a != nil {
			s.auth = a
			s.gate = s.authGate
		}
	}
}

// registerM4 adds the routes of milestone 4.
func (s *Server) registerM4(m *http.ServeMux) {
	if s.auth == nil {
		return
	}
	m.Handle("GET /api/auth/me", s.auth.MeHandler())
	m.Handle("POST /api/auth/login", s.auth.LoginHandler())
	m.Handle("POST /api/auth/logout", s.auth.LogoutHandler())
}

// publicAPI reports whether an /api/ route (pattern path) is reachable
// without being a viewer. Every other /api/ route is gated (deny by default).
func publicAPI(p string) bool {
	return p == "/api/theme.css" || strings.HasPrefix(p, "/api/auth/") || strings.HasPrefix(p, "/api/schema/")
}

// authGate runs before the mux. It classifies the request by the route
// pattern the mux will pick, so encoded or unclean paths cannot reach a data
// route unchecked. Data routes need a viewer; changes under /api/ must pass
// auth.Guard (handlers check roles and CSRF via auth.Require).
func (s *Server) authGate(w http.ResponseWriter, r *http.Request) bool {
	_, pattern := s.mux.Handler(r)
	p := "" // no route: the mux answers 404/405
	if i := strings.IndexByte(pattern, '/'); i >= 0 {
		p = pattern[i:] // strip "METHOD " (patterns here have no host)
	}
	if !strings.HasPrefix(p, "/api/") {
		return true
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if err := auth.Guard(r); err != nil {
			var ge *auth.GuardError
			code, msg := http.StatusForbidden, "forbidden"
			if errors.As(err, &ge) {
				code, msg = ge.Status, ge.Msg
			}
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, code, map[string]string{"error": msg})
			return false
		}
	}
	if !publicAPI(p) && s.auth.Identify(r).Role == auth.RoleNone {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login required"})
		return false
	}
	return true
}

// applyAuth sets the dashboard fields that depend on access control.
func (s *Server) applyAuth(d *dashboard, r *http.Request) {
	if s.auth == nil || !s.auth.Configured() {
		// NoAuth stays true; everybody sees config errors (pre-M4).
		d.NoAuthAck = s.auth != nil && s.auth.NoAuthAcknowledged()
		return
	}
	d.NoAuth = false
	if d.ConfigError != nil && s.auth.Identify(r).User == "" {
		msg := redactedConfigError
		d.ConfigError = &msg
	}
}
