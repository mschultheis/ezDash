package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/editor"
	"github.com/mschultheis/ezdash/internal/schema"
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

// WithEditor enables the config editor API under /api/editor/. It is only
// reachable when a sign-in method is configured, and only for editors.
func WithEditor(st *editor.Store) Option {
	return func(s *Server) { s.editor = st }
}

// registerM4 adds the routes of milestone 4.
func (s *Server) registerM4(m *http.ServeMux) {
	m.HandleFunc("GET /api/schema/{name}", handleSchema)
	if s.editor != nil {
		api := http.NotFoundHandler() // never reached without auth
		if s.auth != nil {
			api = editor.NewHandler(s.editor, s.log, func(h http.Handler) http.Handler {
				return s.auth.Require(auth.RoleEditor, h)
			})
		}
		h := s.editorLock(api)
		for _, method := range []string{"GET", "PUT", "POST", "DELETE"} { // "GET /api/" exists
			m.Handle(method+" "+editor.Prefix, h)
		}
	}
	if s.auth == nil {
		return
	}
	m.Handle("GET /api/auth/me", s.auth.MeHandler())
	m.Handle("POST /api/auth/login", s.auth.LoginHandler())
	m.Handle("POST /api/auth/logout", s.auth.LogoutHandler())
	m.Handle("GET "+auth.OIDCLoginPath, s.auth.OIDCLoginHandler())
	m.Handle("GET "+config.OIDCCallbackPath, s.auth.OIDCCallbackHandler())
}

// editorLock keeps the editor API closed without a configured sign-in
// method (403, also for auth.mode: none) and answers anonymous callers –
// including public viewers – with 401 before the role check.
func (s *Server) editorLock(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if s.auth == nil || !s.auth.Configured() {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "editing requires sign-in"})
			return
		}
		if s.auth.Identify(r).User == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// publicAPI reports whether an /api/ route (pattern path) is reachable
// without being a viewer. Every other /api/ route is gated (deny by default).
func publicAPI(p string) bool {
	return p == "/api/theme.css" || p == "/api/custom.css" || p == "/api/kiosk/session" || strings.HasPrefix(p, "/api/auth/") || strings.HasPrefix(p, "/api/schema/")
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
	// Kiosk displays are unattended screens: they get the anonymous view.
	if p := s.auth.Identify(r); d.ConfigError != nil && (p.User == "" || p.Method == "kiosk") {
		msg := redactedConfigError
		d.ConfigError = &msg
	}
}

// handleSchema serves GET /api/schema/{name}.schema.json (public).
func handleSchema(w http.ResponseWriter, r *http.Request) {
	name, ok := strings.CutSuffix(r.PathValue("name"), ".schema.json")
	var b []byte
	if ok {
		b, ok = schema.FileJSON(name)
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	w.Header().Set("Content-Type", "application/schema+json")
	_, _ = w.Write(b)
}
