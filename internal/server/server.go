// Package server exposes the dashboard API, the SSE stream, the theme CSS and
// the static frontend over HTTP.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/editor"
	"github.com/mschultheis/ezdash/internal/engine"
	"github.com/mschultheis/ezdash/internal/icons"
	"github.com/mschultheis/ezdash/internal/secrets"
)

func init() {
	// Not in every system mime table; the PWA manifest needs the right type.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// Engine is the part of the engine the server needs.
type Engine interface {
	Snapshot() []engine.TileState
	Subscribe() (<-chan engine.TileState, func())
	TileRange(ctx context.Context, id string, rng time.Duration) (engine.RangeResult, error)
}

// ConfigSource returns the last good config and the latest load error
// (implemented by *config.Store).
type ConfigSource interface {
	Current() (*config.Config, error)
}

// Option configures a Server.
type Option func(*Server)

// WithPingInterval sets the SSE keep-alive comment interval (default 15s).
func WithPingInterval(d time.Duration) Option {
	return func(s *Server) {
		if d > 0 {
			s.ping = d
		}
	}
}

// WithLogger sets the logger (default slog.Default()).
func WithLogger(l *slog.Logger) Option {
	return func(s *Server) {
		if l != nil {
			s.log = l
		}
	}
}

const (
	maxRange     = 30 * 24 * time.Hour
	defaultTheme = "graphite"
	csp          = "default-src 'self'; img-src 'self' data: https:; style-src 'self' 'unsafe-inline'"
)

// notBuiltPage is served for the SPA when the embedded frontend has no index.html.
const notBuiltPage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>ezDash</title></head>
<body><p>ezDash frontend not built – run <code>just build</code></p></body></html>
`

// Server is the HTTP handler of ezDash.
type Server struct {
	eng       Engine
	cfg       ConfigSource
	configDir string
	static    fs.FS
	ping      time.Duration
	log       *slog.Logger
	mux       *http.ServeMux
	auth      *auth.Service                                 // nil: no access control (everyone is a viewer)
	gate      func(http.ResponseWriter, *http.Request) bool // false: request answered, stop
	editor    *editor.Store                                 // nil: no editor API
	metrics   http.Handler                                  // nil: metrics.Default

	cmu     sync.Mutex
	cfgSubs map[int]chan struct{}
	nextSub int

	tmu       sync.Mutex
	themeLast map[string]string // theme name -> last logged load outcome

	m5 m5State
}

// New builds the handler. static is the frontend file system (rooted at the
// directory containing index.html).
func New(eng Engine, cfg ConfigSource, configDir string, static fs.FS, opts ...Option) *Server {
	s := &Server{
		eng:       eng,
		cfg:       cfg,
		configDir: configDir,
		static:    static,
		ping:      15 * time.Second,
		log:       slog.Default(),
		cfgSubs:   map[int]chan struct{}{},
	}
	for _, o := range opts {
		o(s)
	}
	m := http.NewServeMux()
	m.HandleFunc("GET /api/dashboard", s.handleDashboard)
	m.HandleFunc("GET /api/state", s.handleState)
	m.HandleFunc("GET /api/stream", s.handleStream)
	m.HandleFunc("GET /api/tiles/{id}/range", s.handleRange)
	m.HandleFunc("GET /api/theme.css", s.handleTheme)
	m.Handle("GET /api/icons/{name}", icons.Handler(configDir, s.iconSettings, nil))
	m.HandleFunc("GET /api/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})
	m.HandleFunc("GET /readyz", s.handleReady)
	m.HandleFunc("GET /", s.handleStatic)
	s.registerM4(m)
	s.registerM5(m)
	s.mux = m
	return s
}

// ServeHTTP sets the security headers and dispatches the request.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Content-Security-Policy", csp)
	if s.gate != nil && !s.gate(w, r) {
		return
	}
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "encoding error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(b)
}

// Dashboard JSON: layout only, never sources, queries, URLs or headers.
type dashboard struct {
	Title       string            `json:"title"`
	Theme       string            `json:"theme"`
	NoAuth      bool              `json:"noAuth"`
	NoAuthAck   bool              `json:"noAuthAcknowledged"` // auth.mode: none – no banner
	ConfigError *string           `json:"configError"`
	ThemeError  *string           `json:"themeError"`
	Pages       []dPage           `json:"pages"`
	Kiosks      map[string]dKiosk `json:"kiosks"`
	Search      dSearch           `json:"search"`
	IconStyle   string            `json:"icon_style"` // mono | brand
}

type dPage struct {
	Name   string   `json:"name"`
	Groups []dGroup `json:"groups"`
}

type dGroup struct {
	Name      string  `json:"name"`
	ShowTitle bool    `json:"showTitle"`
	Tiles     []dTile `json:"tiles"`
}

type dTile struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Icon      string   `json:"icon"`
	Href      string   `json:"href"`
	Widget    string   `json:"widget"`
	W         int      `json:"w"`
	H         int      `json:"h"`
	Sparkline bool     `json:"sparkline"`
	Range     int64    `json:"range"` // seconds, 0 = widget default
	Series    []dBind  `json:"series"`
	Values    []dBind  `json:"values"`
	Mobile    *dMobile `json:"mobile"`
	Keywords  []string `json:"keywords"`
	IconColor string   `json:"icon_color,omitempty"` // mono | brand; "" = dashboard icon_style
	Check     bool     `json:"check"`                // has an HTTP/TCP check (status dot); the target stays server-side
	// Description is the one-line description of a discovered tile.
	Description string `json:"description,omitempty"`
	// Discovered is the source object of a discovered tile
	// ("ingress media/jellyfin"), shown as a marker in edit mode; Stale
	// marks one whose provider has been failing for discovery.stale_after.
	Discovered string `json:"discovered,omitempty"`
	Stale      bool   `json:"stale,omitempty"`
}

type dBind struct {
	Label string `json:"label"`
	Unit  string `json:"unit"`
}

func binds(bs []config.Binding) []dBind {
	out := make([]dBind, 0, len(bs))
	for _, b := range bs {
		out = append(out, dBind{Label: b.Label, Unit: b.Unit})
	}
	return out
}

func buildDashboard(c *config.Config, loadErr error) dashboard {
	d := dashboard{NoAuth: true, Pages: []dPage{}, Kiosks: map[string]dKiosk{}}
	if loadErr != nil {
		msg := secrets.RedactAll(loadErr.Error(), secrets.ProcessValues())
		d.ConfigError = &msg
	}
	if c == nil {
		return d
	}
	d.Title, d.Theme = c.Settings.Title, c.Settings.Theme
	d.Search = dSearch{URL: c.Settings.Search.URL}
	d.IconStyle = c.Settings.IconStyle
	for n, k := range c.Kiosks {
		d.Kiosks[n] = kioskJSON(k)
	}
	for _, p := range c.Pages {
		dp := dPage{Name: p.Name, Groups: []dGroup{}}
		for _, g := range p.Groups {
			dg := dGroup{Name: g.Name, ShowTitle: g.ShowTitle, Tiles: []dTile{}}
			for _, t := range g.Tiles {
				dg.Tiles = append(dg.Tiles, dTile{
					ID: t.ID, Title: t.Title, Icon: t.Icon, Href: t.Href, Widget: t.Widget,
					W: t.Size.W, H: t.Size.H, Sparkline: t.Sparkline,
					Range:  int64(t.Range / time.Second),
					Series: binds(t.Series), Values: binds(t.Values),
					Mobile: mobileJSON(t.Mobile), Keywords: keywordsJSON(t.Keywords),
					Check: t.Check != nil, IconColor: t.IconColor, Description: t.Description,
					Discovered: discoveredRef(t.Discovered), Stale: t.Stale,
				})
			}
			dp.Groups = append(dp.Groups, dg)
		}
		d.Pages = append(d.Pages, dp)
	}
	return d
}

func discoveredRef(r *config.ObjectRef) string {
	if r == nil {
		return ""
	}
	return r.String()
}

// iconSettings reads the icon settings of the current config (reloads apply).
func (s *Server) iconSettings() config.IconSettings {
	if c, _ := s.cfg.Current(); c != nil {
		return c.Settings.Icons
	}
	return config.IconSettings{}
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	c, err := s.cfg.Current()
	d := buildDashboard(c, err)
	s.applyAuth(&d, r)
	s.applyThemeError(&d, c, r)
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	st := s.eng.Snapshot()
	if st == nil {
		st = []engine.TileState{}
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleRange(w http.ResponseWriter, r *http.Request) {
	var rng time.Duration
	if q := r.URL.Query().Get("range"); q != "" {
		d, err := time.ParseDuration(q)
		if err != nil || d <= 0 || d > maxRange {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid range (Go duration, > 0, max 720h)"})
			return
		}
		rng = d
	}
	res, err := s.eng.TileRange(r.Context(), r.PathValue("id"), rng)
	switch {
	case errors.Is(err, engine.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "tile not found"})
	case err != nil:
		// Engine errors are already redacted.
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusOK, res)
	}
}

func (s *Server) handleReady(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if c, _ := s.cfg.Current(); c == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("no config"))
		return
	}
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	css, ok := s.themeCSS(name, r.URL.Query().Has("name"))
	if !ok {
		http.Error(w, "invalid theme name", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(css))
}

// logTheme logs a theme load failure once per distinct error per theme name.
func (s *Server) logTheme(name string, err error) {
	out := ""
	if err != nil {
		out = err.Error()
	}
	s.tmu.Lock()
	if s.themeLast == nil {
		s.themeLast = map[string]string{}
	}
	changed := out != s.themeLast[name]
	s.themeLast[name] = out
	s.tmu.Unlock()
	if changed && err != nil {
		s.log.Error("theme load failed", "theme", name, "err", err)
	}
}

// handleStatic serves frontend files; any other path gets index.html (SPA).
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name != "" && name != "index.html" && path.Base(name) != ".placeholder" && s.static != nil {
		if fi, err := fs.Stat(s.static, name); err == nil && fi.Mode().IsRegular() {
			switch {
			case name == "sw.js": // the browser must see a new worker at once
				w.Header().Set("Cache-Control", "no-cache")
			case strings.HasPrefix(name, "assets/"): // content-hashed build output
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFileFS(w, r, s.static, name)
			return
		}
	}
	page := []byte(notBuiltPage)
	if s.static != nil {
		if b, err := fs.ReadFile(s.static, "index.html"); err == nil {
			page = b
		}
	}
	page = s.withLanguage(page)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(page)
}
