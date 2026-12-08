package server

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/metrics"
	"github.com/mschultheis/ezdash/internal/theme"
)

// maxCustomCSS is the largest custom.css that is served.
const maxCustomCSS = 256 << 10

// m5State holds the state of the milestone 5 routes.
type m5State struct {
	cssWarned sync.Once
}

// registerM5 adds the routes of milestone 5: /metrics (m5-ops) and the
// custom CSS and kiosk routes (m5-ui).
func (s *Server) registerM5(m *http.ServeMux) {
	mh := s.metrics
	if mh == nil {
		mh = metrics.Default.Handler()
	}
	m.Handle("GET /metrics", s.metricsAccess(mh))
	m.HandleFunc("GET /api/custom.css", s.handleCustomCSS)
	if s.auth == nil {
		return
	}
	m.Handle("POST /api/kiosk/session", s.auth.KioskSessionHandler())
	editorOnly := func(h http.HandlerFunc) http.Handler {
		return s.editorLock(s.auth.Require(auth.RoleEditor, h))
	}
	m.Handle("GET /api/editor/kiosk-tokens", editorOnly(s.handleKioskTokens))
	m.Handle("POST /api/editor/kiosk-tokens", editorOnly(s.handleCreateKioskToken))
	m.Handle("DELETE /api/editor/kiosk-tokens/{id}", editorOnly(s.handleRevokeKioskToken))
}

// themeCSS renders the CSS for GET /api/theme.css. name is the optional
// ?name= override; ok is false for a malformed name.
func (s *Server) themeCSS(name string, hasName bool) (css string, ok bool) {
	if hasName {
		if !theme.ValidName(name) {
			return "", false
		}
		// The override is public: it neither logs nor records the name, so
		// arbitrary names cannot flood the log or s.themeLast.
		t, err := theme.Load(name, s.configDir)
		if err != nil {
			t, _ = theme.Builtin(defaultTheme)
		}
		return t.CSS(), true
	}
	name, light := defaultTheme, ""
	if c, _ := s.cfg.Current(); c != nil {
		if c.Settings.Theme != "" {
			name = c.Settings.Theme
		}
		light = c.Settings.ThemeLight
	}
	css = s.loadOrDefault(name).CSS()
	if light != "" {
		if t, err := s.loadTheme(light); err == nil {
			css += t.CSSFor("light")
		}
	}
	return css, true
}

// loadTheme loads a theme and logs a failure once per distinct error.
func (s *Server) loadTheme(name string) (theme.Theme, error) {
	t, err := theme.Load(name, s.configDir)
	s.logTheme(name, err)
	return t, err
}

// loadOrDefault loads a theme, falling back to the built-in graphite.
func (s *Server) loadOrDefault(name string) theme.Theme {
	t, err := s.loadTheme(name)
	if err != nil {
		t, _ = theme.Builtin(defaultTheme)
	}
	return t
}

func (s *Server) handleCustomCSS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	f, err := os.Open(filepath.Join(s.configDir, "custom.css"))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.log.Warn("custom.css unreadable", "err", err)
		}
		return
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxCustomCSS+1))
	if err != nil {
		s.log.Warn("custom.css unreadable", "err", err)
		return
	}
	if len(b) > maxCustomCSS {
		s.m5.cssWarned.Do(func() { s.log.Warn("custom.css too large, ignored", "max_bytes", maxCustomCSS) })
		return
	}
	_, _ = w.Write(b)
}

// applyThemeError sets dashboard.themeError: the theme load error, visible
// to editors, or to everybody when no sign-in is configured.
func (s *Server) applyThemeError(d *dashboard, c *config.Config, r *http.Request) {
	if c == nil {
		return
	}
	var first error
	for _, n := range []string{c.Settings.Theme, c.Settings.ThemeLight} {
		if n == "" {
			continue
		}
		if _, err := s.loadTheme(n); err != nil {
			first = err
			break
		}
	}
	if first == nil {
		return
	}
	if s.auth != nil && s.auth.Configured() && s.auth.Identify(r).Role != auth.RoleEditor {
		return
	}
	msg := first.Error()
	d.ThemeError = &msg
}

// handleKioskTokens serves GET /api/editor/kiosk-tokens: the tokens without
// secrets or hashes.
func (s *Server) handleKioskTokens(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.auth.KioskTokens())
}

// createdKioskToken is the only response that ever carries a kiosk token.
type createdKioskToken struct {
	auth.KioskToken
	Token string `json:"token"`
}

// handleCreateKioskToken serves POST /api/editor/kiosk-tokens with body
// {name, profile}; the profile must be a configured kiosk.
func (s *Server) handleCreateKioskToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string `json:"name"`
		Profile string `json:"profile"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	// A load error comes with the last good config (or nil): checking the
	// profile against it is safe, and without any config nothing is created.
	c, _ := s.cfg.Current()
	if c == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "configuration unavailable"})
		return
	}
	if _, ok := c.Kiosks[body.Profile]; !ok {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "unknown kiosk profile"})
		return
	}
	kt, token, err := s.auth.CreateKioskToken(body.Name, body.Profile)
	switch {
	case err == nil:
	case errors.Is(err, auth.ErrInvalidName), errors.Is(err, auth.ErrInvalidProfile):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, auth.ErrTooManyTokens):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, auth.ErrKioskDisabled):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	default:
		s.log.Error("kiosk token not created", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "kiosk token store not writable"})
		return
	}
	s.log.Info("kiosk token created", "id", kt.ID, "profile", kt.Profile)
	writeJSON(w, http.StatusCreated, createdKioskToken{KioskToken: kt, Token: token})
}

// handleRevokeKioskToken serves DELETE /api/editor/kiosk-tokens/{id}.
func (s *Server) handleRevokeKioskToken(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	switch err := s.auth.RevokeKioskToken(id); {
	case err == nil:
	case errors.Is(err, auth.ErrNotFound), errors.Is(err, auth.ErrKioskDisabled):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "kiosk token not found"})
		return
	default:
		s.log.Error("kiosk token not revoked", "id", id, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "kiosk token store not writable"})
		return
	}
	s.log.Info("kiosk token revoked", "id", id)
	w.WriteHeader(http.StatusNoContent)
}

// WithMetrics sets the handler behind GET /metrics (default: the process
// registry metrics.Default).
func WithMetrics(h http.Handler) Option {
	return func(s *Server) { s.metrics = h }
}

// metricsSettings reads metrics.* from the current config; a degraded
// config yields the defaults (enabled, not public).
func metricsSettings(cfg ConfigSource) (disabled, public bool) {
	if c, _ := cfg.Current(); c != nil {
		return c.Settings.Metrics.Disabled, c.Settings.Metrics.Public
	}
	return false, false
}

// metricsAccess checks metrics.enabled and, once a sign-in method is
// configured, metrics.public or a viewer identity (authGate only covers
// /api/). Settings are read per request so reloads apply.
func (s *Server) metricsAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		disabled, public := metricsSettings(s.cfg)
		if disabled {
			http.NotFound(w, r)
			return
		}
		if s.auth != nil && s.auth.Configured() && !public && s.auth.Identify(r).Role == auth.RoleNone {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// MetricsHandler serves h on the separate metrics listener: only
// GET /metrics and /healthz, no auth, 404 while metrics.enabled is false.
func MetricsHandler(cfg ConfigSource, h http.Handler) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if disabled, _ := metricsSettings(cfg); disabled {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte("ok"))
	})
	return m
}
