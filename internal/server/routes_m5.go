package server

import (
	"net/http"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/metrics"
)

// WithMetrics sets the handler behind GET /metrics (default: the process
// registry metrics.Default).
func WithMetrics(h http.Handler) Option {
	return func(s *Server) { s.metrics = h }
}

// registerM5 adds the routes of milestone 5.
func (s *Server) registerM5(m *http.ServeMux) {
	h := s.metrics
	if h == nil {
		h = metrics.Default.Handler()
	}
	m.Handle("GET /metrics", s.metricsAccess(h))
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
