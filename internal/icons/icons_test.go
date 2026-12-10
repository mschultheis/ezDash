package icons

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
)

const (
	userSVG   = `<svg xmlns="http://www.w3.org/2000/svg"><title>user</title></svg>`
	remoteSVG = `<svg xmlns="http://www.w3.org/2000/svg"><title>remote</title></svg>`
	pngBytes  = "\x89PNG\r\n\x1a\nrest"
)

func off() config.IconSettings { return config.IconSettings{} }

func get(h http.Handler, name string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.Handle("GET /api/icons/{name}", h)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/icons/"+name, nil))
	return w
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

type remoteSrv struct {
	*httptest.Server
	hits atomic.Int32
}

func newRemote(t *testing.T, h http.HandlerFunc) *remoteSrv {
	t.Helper()
	r := &remoteSrv{}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		r.hits.Add(1)
		h(w, q)
	}))
	t.Cleanup(r.Close)
	return r
}

func svgOK(w http.ResponseWriter, q *http.Request) {
	if strings.HasPrefix(q.URL.Path, "/svg/") {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte(remoteSVG))
		return
	}
	http.NotFound(w, q)
}

func on(r *remoteSrv) func() config.IconSettings {
	return func() config.IconSettings { return config.IconSettings{Remote: true, RemoteBase: r.URL} }
}

func TestIconLookupOrder(t *testing.T) {
	dir := t.TempDir()
	r := newRemote(t, svgOK)
	h := Handler(dir, on(r), r.Client())

	// bundled beats remote
	w := get(h, "grafana")
	if w.Code != 200 || strings.Contains(w.Body.String(), "remote") {
		t.Fatalf("bundled: %d", w.Code)
	}
	// user beats bundled
	write(t, filepath.Join(dir, "icons", "grafana.svg"), userSVG)
	if w = get(h, "grafana"); !strings.Contains(w.Body.String(), "user") {
		t.Fatalf("user icon not served: %s", w.Body)
	}
	// user png
	write(t, filepath.Join(dir, "icons", "mine.png"), pngBytes)
	if w = get(h, "mine"); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("user png: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if r.hits.Load() != 0 {
		t.Fatalf("remote contacted for local icons")
	}
	// remote is the last resort
	if w = get(h, "someservice"); !strings.Contains(w.Body.String(), "remote") {
		t.Fatalf("remote: %d %s", w.Code, w.Body)
	}
}

func TestIconBadName(t *testing.T) {
	h := Handler(t.TempDir(), off, nil)
	for _, n := range []string{"..%2Fx", "A", "x.svg", "-x", "a%2Fb"} {
		if w := get(h, n); w.Code != 404 {
			t.Errorf("%q: %d", n, w.Code)
		}
	}
}

func TestIconSymlinkEscape(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.svg")
	write(t, outside, userSVG)
	if err := os.MkdirAll(filepath.Join(dir, "icons"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "icons", "leak.svg")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if w := get(Handler(dir, off, nil), "leak"); w.Code != 404 {
		t.Fatalf("got %d", w.Code)
	}
}

func TestIconHeaders(t *testing.T) {
	w := get(Handler(t.TempDir(), off, nil), "jellyfin")
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	for k, v := range map[string]string{
		"Content-Type":            "image/svg+xml",
		"Cache-Control":           "public, max-age=86400",
		"Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'",
	} {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q", k, got)
		}
	}
}

func TestRemoteIconCached(t *testing.T) {
	dir := t.TempDir()
	r := newRemote(t, svgOK)
	h := Handler(dir, on(r), r.Client())
	for i := 0; i < 2; i++ {
		if w := get(h, "newthing"); w.Code != 200 || !strings.Contains(w.Body.String(), "remote") {
			t.Fatalf("request %d: %d", i, w.Code)
		}
	}
	if r.hits.Load() != 1 {
		t.Fatalf("remote hits = %d, want 1", r.hits.Load())
	}
	if _, err := os.Stat(filepath.Join(dir, ".ezdash", "icons", "newthing.svg")); err != nil {
		t.Fatal(err)
	}
	// a new handler (restart) still serves from the cache
	if w := get(Handler(dir, on(r), r.Client()), "newthing"); w.Code != 200 || r.hits.Load() != 1 {
		t.Fatalf("restart: %d hits=%d", w.Code, r.hits.Load())
	}
}

func TestRemoteIconPNGFallback(t *testing.T) {
	r := newRemote(t, func(w http.ResponseWriter, q *http.Request) {
		if strings.HasPrefix(q.URL.Path, "/png/") {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte(pngBytes))
			return
		}
		http.NotFound(w, q)
	})
	w := get(Handler(t.TempDir(), on(r), r.Client()), "pngonly")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("%d %s", w.Code, w.Header().Get("Content-Type"))
	}
}

func TestRemoteIconMissCached(t *testing.T) {
	dir := t.TempDir()
	r := newRemote(t, func(w http.ResponseWriter, q *http.Request) { http.NotFound(w, q) })
	h := Handler(dir, on(r), r.Client())
	get(h, "nothere")
	n := r.hits.Load()
	if w := get(h, "nothere"); w.Code != 404 || r.hits.Load() != n {
		t.Fatalf("second request hit remote: %d hits=%d/%d", w.Code, r.hits.Load(), n)
	}
	// after 24 h the miss is retried
	miss := filepath.Join(dir, ".ezdash", "icons", "nothere.miss")
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(miss, old, old); err != nil {
		t.Fatal(err)
	}
	get(h, "nothere")
	if r.hits.Load() == n {
		t.Fatal("expired miss was not retried")
	}
}

func TestRemoteIconTooLarge(t *testing.T) {
	dir := t.TempDir()
	r := newRemote(t, func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte("<svg>" + strings.Repeat("a", maxRemoteSize) + "</svg>"))
	})
	if w := get(Handler(dir, on(r), r.Client()), "huge"); w.Code != 404 {
		t.Fatalf("got %d", w.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, ".ezdash", "icons", "huge.svg")); err == nil {
		t.Fatal("oversized icon cached")
	}
}

func TestRemoteIconWrongType(t *testing.T) {
	dir := t.TempDir()
	r := newRemote(t, func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<svg></svg>"))
	})
	if w := get(Handler(dir, on(r), r.Client()), "html"); w.Code != 404 {
		t.Fatalf("got %d", w.Code)
	}
	for _, e := range []string{"svg", "png"} {
		if _, err := os.Stat(filepath.Join(dir, ".ezdash", "icons", "html."+e)); err == nil {
			t.Fatalf("cached as %s", e)
		}
	}
}

func TestRemoteIconNotSVG(t *testing.T) {
	r := newRemote(t, func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte("<html><body/></html>"))
	})
	if w := get(Handler(t.TempDir(), on(r), r.Client()), "fake"); w.Code != 404 {
		t.Fatalf("got %d", w.Code)
	}
}

func TestRemoteRedirectOtherHostRefused(t *testing.T) {
	other := newRemote(t, svgOK)
	r := newRemote(t, func(w http.ResponseWriter, q *http.Request) {
		http.Redirect(w, q, other.URL+q.URL.Path, http.StatusFound)
	})
	// 127.0.0.1:<other port> differs from the base host:port
	if w := get(Handler(t.TempDir(), on(r), r.Client()), "redir"); w.Code != 404 {
		t.Fatalf("got %d", w.Code)
	}
	if other.hits.Load() != 0 {
		t.Fatal("redirect to another host was followed")
	}
}

func TestRemoteOff(t *testing.T) {
	r := newRemote(t, svgOK)
	if w := get(Handler(t.TempDir(), off, r.Client()), "unknownthing"); w.Code != 404 || r.hits.Load() != 0 {
		t.Fatalf("%d hits=%d", w.Code, r.hits.Load())
	}
}

func TestBundledAllValid(t *testing.T) {
	n := 0
	_ = fs.WalkDir(bundled, "svg", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, _ := bundled.ReadFile(p)
		n++
		if !validate(b, true) || len(b) > 200<<10 {
			t.Errorf("%s invalid or too large", p)
		}
		return nil
	})
	if n < 30 || !Has("grafana") || Has("nope") || Has("../x") {
		t.Fatalf("bundled set: %d files", n)
	}
}

func TestRemoteSingleFlight(t *testing.T) {
	r := newRemote(t, func(w http.ResponseWriter, q *http.Request) {
		time.Sleep(150 * time.Millisecond)
		svgOK(w, q)
	})
	h := Handler(t.TempDir(), on(r), r.Client())
	const n = 8
	codes := make(chan int, n)
	for i := 0; i < n; i++ {
		go func() { codes <- get(h, "slowone").Code }()
	}
	for i := 0; i < n; i++ {
		if c := <-codes; c != 200 {
			t.Fatalf("code %d", c)
		}
	}
	if r.hits.Load() != 1 {
		t.Fatalf("remote hits = %d, want 1", r.hits.Load())
	}
}

func TestRemoteTransientErrorNoMiss(t *testing.T) {
	dir := t.TempDir()
	var fail atomic.Bool
	fail.Store(true)
	r := newRemote(t, func(w http.ResponseWriter, q *http.Request) {
		if fail.Load() {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		svgOK(w, q)
	})
	h := Handler(dir, on(r), r.Client())
	if w := get(h, "flaky"); w.Code != 404 {
		t.Fatalf("got %d", w.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, ".ezdash", "icons", "flaky.miss")); err == nil {
		t.Fatal("5xx wrote a .miss file")
	}
	fail.Store(false)
	if w := get(h, "flaky"); w.Code != 200 {
		t.Fatalf("retry got %d", w.Code)
	}
}

// I4: names are capped at 64 characters; longer ones are refused before any
// remote fetch.
func TestIconNameTooLong(t *testing.T) {
	r := newRemote(t, svgOK)
	h := Handler(t.TempDir(), on(r), r.Client())
	if w := get(h, strings.Repeat("a", 64)); w.Code != 200 {
		t.Fatalf("64 chars: %d", w.Code)
	}
	hits := r.hits.Load()
	if w := get(h, strings.Repeat("a", 65)); w.Code != 404 {
		t.Fatalf("65 chars: %d", w.Code)
	}
	if r.hits.Load() != hits {
		t.Fatal("overlong name fetched remotely")
	}
}

// I4: the single-flight entry of a name is removed once its fetch is done.
func TestRemoteFlightMapCleared(t *testing.T) {
	r := newRemote(t, svgOK)
	h := Handler(t.TempDir(), on(r), r.Client()).(*handler)
	for _, n := range []string{"one", "two", "nothere"} {
		get(h, n)
	}
	h.mu.Lock()
	n := len(h.flight)
	h.mu.Unlock()
	if n != 0 {
		t.Fatalf("flight map holds %d entries", n)
	}
}

// I4: at most maxRemoteFetches remote fetches run at once.
func TestRemoteFetchesLimited(t *testing.T) {
	var cur, peak atomic.Int32
	r := newRemote(t, func(w http.ResponseWriter, q *http.Request) {
		c := cur.Add(1)
		for p := peak.Load(); c > p && !peak.CompareAndSwap(p, c); p = peak.Load() {
		}
		time.Sleep(50 * time.Millisecond)
		cur.Add(-1)
		svgOK(w, q)
	})
	h := Handler(t.TempDir(), on(r), r.Client())
	const n = 12
	done := make(chan int, n)
	for i := 0; i < n; i++ {
		go func() { done <- get(h, "icon-"+strings.Repeat("x", i+1)).Code }()
	}
	for i := 0; i < n; i++ {
		if c := <-done; c != 200 {
			t.Fatalf("code %d", c)
		}
	}
	if p := peak.Load(); p > maxRemoteFetches {
		t.Fatalf("peak concurrent fetches = %d, want <= %d", p, maxRemoteFetches)
	}
}
