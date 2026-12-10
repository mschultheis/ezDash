// Package icons serves tile icons at /api/icons/{name}: user icons from the
// config directory, then the bundled set, then (optionally) the remote
// dashboard-icons set fetched and cached by the server.
package icons

import (
	"bytes"
	"embed"
	"encoding/xml"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
)

//go:embed svg/*.svg
var bundled embed.FS

const (
	maxRemoteSize = 512 << 10
	maxUserSize   = 2 << 20
	fetchTimeout  = 5 * time.Second
	missTTL       = 24 * time.Hour
	svgCSP        = "default-src 'none'; style-src 'unsafe-inline'"
	// maxRemoteFetches bounds the remote fetches running at once, so many
	// distinct unknown names cannot open many outbound connections.
	maxRemoteFetches = 4
)

// nameRe is an icon name: at most 64 characters (web/src/lib/icon.ts has
// the same rule).
var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Has reports whether name is part of the bundled set.
func Has(name string) bool {
	if !nameRe.MatchString(name) {
		return false
	}
	_, err := bundled.ReadFile("svg/" + name + ".svg")
	return err == nil
}

type icon struct {
	data []byte
	svg  bool
}

type handler struct {
	dir      string // <configDir>/icons
	cacheDir string // <configDir>/.ezdash/icons
	settings func() config.IconSettings
	httpc    *http.Client

	mu     sync.Mutex
	flight map[string]*flight
	fetchc chan struct{} // semaphore, maxRemoteFetches slots
}

// flight serializes the lookups of one name; n counts holders and waiters
// so the entry is removed when the last one is done.
type flight struct {
	mu sync.Mutex
	n  int
}

// Handler serves GET /api/icons/{name}. The name is the last path element.
// settings is read per request so config reloads apply; httpc is used for
// remote fetches (nil: a default client).
func Handler(configDir string, settings func() config.IconSettings, httpc *http.Client) http.Handler {
	if httpc == nil {
		httpc = &http.Client{}
	}
	c := *httpc // own copy: redirect policy and timeout are ours
	c.Timeout = fetchTimeout
	return &handler{
		dir:      filepath.Join(configDir, "icons"),
		cacheDir: filepath.Join(configDir, ".ezdash", "icons"),
		settings: settings,
		httpc:    &c,
		flight:   map[string]*flight{},
		fetchc:   make(chan struct{}, maxRemoteFetches),
	}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		name = strings.TrimPrefix(r.URL.Path, "/api/icons/")
	}
	if !nameRe.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	ic, ok := h.lookup(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	hd := w.Header()
	hd.Set("Cache-Control", "public, max-age=86400")
	hd.Set("X-Content-Type-Options", "nosniff")
	if ic.svg {
		hd.Set("Content-Type", "image/svg+xml")
		hd.Set("Content-Security-Policy", svgCSP)
	} else {
		hd.Set("Content-Type", "image/png")
	}
	_, _ = w.Write(ic.data)
}

func (h *handler) lookup(name string) (icon, bool) {
	if ic, ok := h.user(name); ok {
		return ic, true
	}
	if b, err := bundled.ReadFile("svg/" + name + ".svg"); err == nil {
		return icon{b, true}, true
	}
	st := h.settings()
	if !st.Remote || st.RemoteBase == "" {
		return icon{}, false
	}
	return h.remote(name, st.RemoteBase)
}

// user reads <config>/icons/<name>.svg|png; files resolving outside the icons
// directory (symlinks) are refused.
func (h *handler) user(name string) (icon, bool) {
	root, err := filepath.EvalSymlinks(h.dir)
	if err != nil {
		return icon{}, false
	}
	for _, ext := range []string{"svg", "png"} {
		p, err := filepath.EvalSymlinks(filepath.Join(h.dir, name+"."+ext))
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(root, p); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(f, maxUserSize+1))
		_ = f.Close()
		if err != nil || len(b) > maxUserSize {
			continue
		}
		return icon{b, ext == "svg"}, true
	}
	return icon{}, false
}

func (h *handler) lock(name string) func() {
	h.mu.Lock()
	f := h.flight[name]
	if f == nil {
		f = &flight{}
		h.flight[name] = f
	}
	f.n++
	h.mu.Unlock()
	f.mu.Lock()
	return func() {
		f.mu.Unlock()
		h.mu.Lock()
		if f.n--; f.n == 0 {
			delete(h.flight, name)
		}
		h.mu.Unlock()
	}
}

func (h *handler) cached(name string) (icon, bool) {
	for _, ext := range []string{"svg", "png"} {
		if b, err := os.ReadFile(filepath.Join(h.cacheDir, name+"."+ext)); err == nil && validate(b, ext == "svg") {
			return icon{b, ext == "svg"}, true
		}
	}
	return icon{}, false
}

func (h *handler) recentMiss(name string) bool {
	fi, err := os.Stat(filepath.Join(h.cacheDir, name+".miss"))
	return err == nil && time.Since(fi.ModTime()) < missTTL
}

// remote serves from the cache or fetches once per name at a time.
func (h *handler) remote(name, base string) (icon, bool) {
	unlock := h.lock(name)
	defer unlock()
	if ic, ok := h.cached(name); ok {
		return ic, true
	}
	if h.recentMiss(name) {
		return icon{}, false
	}
	h.fetchc <- struct{}{}
	defer func() { <-h.fetchc }()
	base = strings.TrimRight(base, "/")
	definitive := true
	for _, c := range []struct {
		path, ext string
	}{{"/svg/" + name + ".svg", "svg"}, {"/png/" + name + ".png", "png"}} {
		b, status := h.fetch(base+c.path, c.ext == "svg")
		switch {
		case b != nil:
			h.store(name+"."+c.ext, b)
			return icon{b, c.ext == "svg"}, true
		case status == errTransient:
			definitive = false
		}
	}
	if definitive { // transient failures (network down) are retried next time
		h.store(name+".miss", nil)
	}
	return icon{}, false
}

type fetchStatus int

const (
	errRejected fetchStatus = iota
	errTransient
)

func (h *handler) fetch(u string, svg bool) ([]byte, fetchStatus) {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, errRejected
	}
	host := req.URL.Host
	c := *h.httpc
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if r.URL.Host != host || len(via) > 3 {
			return errors.New("redirect refused")
		}
		return nil
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, errTransient
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 500 {
		return nil, errTransient
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errRejected
	}
	mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	want := "image/png"
	if svg {
		want = "image/svg+xml"
	}
	if mt != want {
		return nil, errRejected
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxRemoteSize+1))
	if err != nil {
		return nil, errTransient
	}
	if len(b) > maxRemoteSize || !validate(b, svg) {
		return nil, errRejected
	}
	return b, errRejected
}

// store writes atomically; cache errors are not fatal (the icon is still served).
func (h *handler) store(file string, b []byte) {
	if err := os.MkdirAll(h.cacheDir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(h.cacheDir, ".tmp-*")
	if err != nil {
		return
	}
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), filepath.Join(h.cacheDir, file)) != nil {
		_ = os.Remove(tmp.Name())
	}
}

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// validate checks a PNG signature or that an SVG is well-formed XML with an
// <svg> root element.
func validate(b []byte, svg bool) bool {
	if !svg {
		return bytes.HasPrefix(b, pngMagic)
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	root := false
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return root
		}
		if err != nil {
			return false
		}
		if se, ok := t.(xml.StartElement); ok && !root {
			if se.Name.Local != "svg" {
				return false
			}
			root = true
		}
	}
}
