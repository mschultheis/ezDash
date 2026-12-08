package server

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/theme"
)

// maxCustomCSS is the largest custom.css that is served.
const maxCustomCSS = 256 << 10

// m5State holds the state of the milestone 5 routes.
type m5State struct {
	cssWarned sync.Once
}

// registerM5 adds the routes of milestone 5.
func (s *Server) registerM5(m *http.ServeMux) {
	m.HandleFunc("GET /api/custom.css", s.handleCustomCSS)
}

// themeCSS renders the CSS for GET /api/theme.css. name is the optional
// ?name= override; ok is false for a malformed name.
func (s *Server) themeCSS(name string, hasName bool) (css string, ok bool) {
	if hasName {
		if !theme.ValidName(name) {
			return "", false
		}
		return s.loadOrDefault(name).CSS(), true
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
