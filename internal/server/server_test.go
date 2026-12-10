package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/engine"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// fakeEngine implements Engine. Publish sends a state to all subscribers.
type fakeEngine struct {
	mu     sync.Mutex
	states []engine.TileState
	subs   map[int]chan engine.TileState
	next   int
	rng    func(id string, d time.Duration) (engine.RangeResult, error)
	gotRng time.Duration
}

func newFakeEngine(states ...engine.TileState) *fakeEngine {
	return &fakeEngine{states: states, subs: map[int]chan engine.TileState{}}
}

func (f *fakeEngine) Snapshot() []engine.TileState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]engine.TileState(nil), f.states...)
}

func (f *fakeEngine) Subscribe() (<-chan engine.TileState, func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.next
	f.next++
	ch := make(chan engine.TileState, 16)
	f.subs[id] = ch
	return ch, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if c, ok := f.subs[id]; ok {
			delete(f.subs, id)
			close(c)
		}
	}
}

func (f *fakeEngine) subCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.subs)
}

func (f *fakeEngine) Publish(s engine.TileState) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.subs {
		c <- s
	}
}

func (f *fakeEngine) TileRange(_ context.Context, id string, d time.Duration) (engine.RangeResult, error) {
	f.mu.Lock()
	f.gotRng = d
	f.mu.Unlock()
	if f.rng != nil {
		return f.rng(id, d)
	}
	if id != "cpu" {
		return engine.RangeResult{}, engine.ErrNotFound
	}
	return engine.RangeResult{Labels: []string{"t", "cpu"}, Units: []string{"", "%"}, Data: [][]*float64{{}, {}}}, nil
}

type fakeStore struct {
	cfg *config.Config
	err error
}

func (s fakeStore) Current() (*config.Config, error) { return s.cfg, s.err }

func testConfig() *config.Config {
	return &config.Config{
		Settings: config.Settings{Title: "Lab", Theme: "graphite", DefaultInterval: 30 * time.Second},
		Sources: map[string]config.SourceConfig{
			"vm": {Name: "vm", Type: "prometheus", URL: "http://user:pw@vm.internal:8428", Headers: map[string]string{"Authorization": "Bearer ${EZDASH_SECRET_VM}"}},
		},
		Pages: []config.Page{{
			Name: "Home",
			Groups: []config.Group{{
				Name: "Infra", ShowTitle: true,
				Tiles: []config.Tile{
					{ID: "cpu", Title: "CPU", Icon: "cpu", Widget: "stat", Size: config.Size{W: 2, H: 2}, Sparkline: true, Range: time.Hour,
						Values: []config.Binding{{Label: "CPU", Source: "vm", Query: `sum(rate(node_cpu_seconds_total[5m]))`, Unit: "%"}}},
					{ID: "link", Title: "Docs", Href: "https://example.org", Widget: "link", Size: config.Size{W: 2, H: 1}},
				},
			}},
		}},
	}
}

var testStatic = fstest.MapFS{
	"index.html":    {Data: []byte("<!doctype html><title>ezDash app</title>")},
	"assets/app.js": {Data: []byte("console.log(1)")},
}

func newTestServer(t *testing.T, eng Engine, st ConfigSource, static fstest.MapFS, opts ...Option) *httptest.Server {
	t.Helper()
	h := New(eng, st, t.TempDir(), static, opts...)
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts
}

func get(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestDashboardHidesQueries(t *testing.T) {
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig()}, testStatic)
	resp, body := get(t, ts.URL+"/api/dashboard")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Eq(t, resp.Header.Get("Content-Type"), "application/json")
	for _, bad := range []string{`"query"`, "node_cpu_seconds_total", "vm.internal", "EZDASH_SECRET", "Authorization", `"source"`, `"vm"`} {
		testutil.Require(t, !strings.Contains(body, bad), "body leaks ", bad, ": ", body)
	}
}

func TestDashboardShape(t *testing.T) {
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig(), err: errors.New("dashboard.yaml: bad")}, testStatic)
	_, body := get(t, ts.URL+"/api/dashboard")
	var got map[string]any
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	testutil.Eq(t, got["title"], "Lab")
	testutil.Eq(t, got["theme"], "graphite")
	testutil.Eq(t, got["noAuth"], true)
	testutil.Eq(t, got["configError"], "dashboard.yaml: bad")
	page := got["pages"].([]any)[0].(map[string]any)
	testutil.Eq(t, page["name"], "Home")
	group := page["groups"].([]any)[0].(map[string]any)
	testutil.Eq(t, group["name"], "Infra")
	testutil.Eq(t, group["showTitle"], true)
	tiles := group["tiles"].([]any)
	cpu := tiles[0].(map[string]any)
	testutil.Eq(t, cpu, map[string]any{
		"id": "cpu", "title": "CPU", "icon": "cpu", "href": "", "widget": "stat",
		"w": 2.0, "h": 2.0, "sparkline": true, "range": 3600.0, "mobile": nil, "keywords": []any{}, "check": false,
		"series": []any{},
		"values": []any{map[string]any{"label": "CPU", "unit": "%"}},
	})
	link := tiles[1].(map[string]any)
	testutil.Eq(t, link["values"], []any{}) // arrays never null
	testutil.Eq(t, link["series"], []any{})
	testutil.Eq(t, link["range"], 0.0)
	testutil.Eq(t, link["icon"], "")
}

func TestDashboardCheckFlagHidesTarget(t *testing.T) {
	cfg := testConfig()
	cfg.Pages[0].Groups[0].Tiles[1].Check = &config.Check{HTTP: "http://secret-host.internal:3000/health"}
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: cfg}, testStatic)
	_, body := get(t, ts.URL+"/api/dashboard")
	testutil.Require(t, strings.Contains(body, `"check":true`), "link tile reports its check: ", body)
	testutil.Require(t, !strings.Contains(body, "secret-host"), "check target leaks: ", body)
}

func TestDashboardConfigErrorNull(t *testing.T) {
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig()}, testStatic)
	_, body := get(t, ts.URL+"/api/dashboard")
	testutil.Require(t, strings.Contains(body, `"configError":null`), body)
}

func TestStateEndpoint(t *testing.T) {
	eng := newFakeEngine(engine.TileState{ID: "cpu", Status: "ok", Values: []engine.ValueState{}})
	ts := newTestServer(t, eng, fakeStore{cfg: testConfig()}, testStatic)
	resp, body := get(t, ts.URL+"/api/state")
	testutil.Eq(t, resp.StatusCode, 200)
	var got []engine.TileState
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	testutil.Eq(t, len(got), 1)
	testutil.Eq(t, got[0].ID, "cpu")
}

// sseReader reads "event:"/"data:" pairs and comment lines from a stream.
type sseEvent struct{ name, data, comment string }

func readEvents(r io.Reader) <-chan sseEvent {
	out := make(chan sseEvent, 64)
	go func() {
		defer close(out)
		sc := bufio.NewScanner(r)
		var ev sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if ev != (sseEvent{}) {
					out <- ev
				}
				ev = sseEvent{}
			case strings.HasPrefix(line, ":"):
				out <- sseEvent{comment: strings.TrimSpace(line[1:])}
			case strings.HasPrefix(line, "event: "):
				ev.name = line[len("event: "):]
			case strings.HasPrefix(line, "data: "):
				ev.data = line[len("data: "):]
			}
		}
	}()
	return out
}

func openStream(t *testing.T, url string) (*http.Response, <-chan sseEvent, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", url+"/api/stream", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); resp.Body.Close() })
	return resp, readEvents(resp.Body), cancel
}

func next(t *testing.T, evs <-chan sseEvent, want func(sseEvent) bool) sseEvent {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		select {
		case ev, ok := <-evs:
			if !ok {
				t.Fatal("stream closed")
			}
			if want(ev) {
				return ev
			}
		case <-deadline:
			t.Fatal("no matching event within 1s")
		}
	}
}

func TestStreamSendsState(t *testing.T) {
	eng := newFakeEngine()
	ts := newTestServer(t, eng, fakeStore{cfg: testConfig()}, testStatic)
	resp, evs, _ := openStream(t, ts.URL)
	testutil.Eq(t, resp.Header.Get("Content-Type"), "text/event-stream")
	testutil.Eq(t, resp.Header.Get("Cache-Control"), "no-cache")
	testutil.Eq(t, resp.Header.Get("X-Accel-Buffering"), "no")
	waitFor(t, func() bool { return eng.subCount() == 1 })
	eng.Publish(engine.TileState{ID: "cpu", Status: "warn", Values: []engine.ValueState{}})
	ev := next(t, evs, func(e sseEvent) bool { return e.name == "state" })
	var s engine.TileState
	if err := json.Unmarshal([]byte(ev.data), &s); err != nil {
		t.Fatal(err)
	}
	testutil.Eq(t, s.ID, "cpu")
	testutil.Eq(t, s.Status, "warn")
}

func TestStreamSendsInitialSnapshot(t *testing.T) {
	eng := newFakeEngine(
		engine.TileState{ID: "a", Status: "ok", Values: []engine.ValueState{}},
		engine.TileState{ID: "b", Status: "error", Values: []engine.ValueState{}},
	)
	ts := newTestServer(t, eng, fakeStore{cfg: testConfig()}, testStatic)
	_, evs, _ := openStream(t, ts.URL)
	var ids []string
	for range 2 {
		ev := next(t, evs, func(e sseEvent) bool { return e.name == "state" })
		var s engine.TileState
		if err := json.Unmarshal([]byte(ev.data), &s); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.ID)
	}
	testutil.Eq(t, ids, []string{"a", "b"})
}

func TestStreamConfigEventPingAndUnsubscribe(t *testing.T) {
	eng := newFakeEngine()
	h := New(eng, fakeStore{cfg: testConfig()}, t.TempDir(), testStatic, WithPingInterval(20*time.Millisecond))
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	_, evs, cancel := openStream(t, ts.URL)
	next(t, evs, func(e sseEvent) bool { return e.comment == "ping" })
	waitFor(t, func() bool { return eng.subCount() == 1 })
	h.NotifyConfig()
	ev := next(t, evs, func(e sseEvent) bool { return e.name == "config" })
	testutil.Eq(t, ev.data, "{}")
	cancel()
	waitFor(t, func() bool { return eng.subCount() == 0 })
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met within 1s")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRangeValidation(t *testing.T) {
	eng := newFakeEngine()
	ts := newTestServer(t, eng, fakeStore{cfg: testConfig()}, testStatic)
	for _, c := range []struct {
		path string
		code int
	}{
		{"/api/tiles/cpu/range?range=abc", 400},
		{"/api/tiles/cpu/range?range=60d", 400},
		{"/api/tiles/cpu/range?range=721h", 400},
		{"/api/tiles/cpu/range?range=0s", 400},
		{"/api/tiles/cpu/range?range=-1h", 400},
		{"/api/tiles/nope/range?range=6h", 404},
		{"/api/tiles/cpu/range?range=720h", 200},
		{"/api/tiles/cpu/range", 200},
	} {
		resp, body := get(t, ts.URL+c.path)
		testutil.Require(t, resp.StatusCode == c.code, c.path, ": got ", resp.StatusCode, " want ", c.code, " body ", body)
	}
	resp, body := get(t, ts.URL+"/api/tiles/cpu/range?range=6h")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Eq(t, resp.Header.Get("Content-Type"), "application/json")
	testutil.Require(t, strings.Contains(body, `"labels":["t","cpu"]`), body)
	eng.mu.Lock()
	testutil.Eq(t, eng.gotRng, 6*time.Hour)
	eng.mu.Unlock()
	get(t, ts.URL+"/api/tiles/cpu/range")
	eng.mu.Lock()
	testutil.Eq(t, eng.gotRng, time.Duration(0))
	eng.mu.Unlock()
}

func TestRangeUpstreamError(t *testing.T) {
	eng := newFakeEngine()
	eng.rng = func(string, time.Duration) (engine.RangeResult, error) {
		return engine.RangeResult{}, errors.New("source vm: connection refused")
	}
	ts := newTestServer(t, eng, fakeStore{cfg: testConfig()}, testStatic)
	resp, body := get(t, ts.URL+"/api/tiles/cpu/range?range=1h")
	testutil.Eq(t, resp.StatusCode, 502)
	testutil.Eq(t, resp.Header.Get("Content-Type"), "application/json")
	var got map[string]string
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err, body)
	}
	testutil.Eq(t, got["error"], "source vm: connection refused")
}

func TestSPAFallback(t *testing.T) {
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig()}, testStatic)
	for _, p := range []string{"/", "/irgendwas", "/some/deep/path"} {
		resp, body := get(t, ts.URL+p)
		testutil.Eq(t, resp.StatusCode, 200)
		testutil.Require(t, strings.Contains(body, "ezDash app"), p, ": ", body)
		testutil.Require(t, strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html"), p)
	}
	resp, body := get(t, ts.URL+"/assets/app.js")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Eq(t, body, "console.log(1)")
	resp, _ = get(t, ts.URL+"/api/nope")
	testutil.Eq(t, resp.StatusCode, 404)
}

func TestNotBuiltFallback(t *testing.T) {
	static := fstest.MapFS{".placeholder": {Data: []byte{}}}
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig()}, static)
	for _, p := range []string{"/", "/irgendwas", "/.placeholder"} {
		resp, body := get(t, ts.URL+p)
		testutil.Eq(t, resp.StatusCode, 200)
		testutil.Require(t, strings.Contains(body, "frontend not built"), p, ": ", body)
	}
}

func TestSecurityHeaders(t *testing.T) {
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig()}, testStatic)
	for _, p := range []string{"/", "/api/dashboard", "/api/nope", "/healthz", "/api/theme.css"} {
		resp, _ := get(t, ts.URL+p)
		testutil.Eq(t, resp.Header.Get("X-Content-Type-Options"), "nosniff")
		testutil.Eq(t, resp.Header.Get("Referrer-Policy"), "same-origin")
		testutil.Eq(t, resp.Header.Get("Content-Security-Policy"), "default-src 'self'; img-src 'self' data: https:; style-src 'self' 'unsafe-inline'")
	}
}

func TestHealth(t *testing.T) {
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig()}, testStatic)
	resp, body := get(t, ts.URL+"/healthz")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Eq(t, body, "ok")
	resp, _ = get(t, ts.URL+"/readyz")
	testutil.Eq(t, resp.StatusCode, 200)

	ts2 := newTestServer(t, newFakeEngine(), fakeStore{}, testStatic)
	resp, _ = get(t, ts2.URL+"/readyz")
	testutil.Eq(t, resp.StatusCode, 503)
}

func TestThemeCSS(t *testing.T) {
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig()}, testStatic)
	resp, body := get(t, ts.URL+"/api/theme.css")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Eq(t, resp.Header.Get("Content-Type"), "text/css; charset=utf-8")
	testutil.Eq(t, resp.Header.Get("Cache-Control"), "no-cache")
	testutil.Require(t, strings.Contains(body, "#16171a"), body)
}

func TestThemeFallback(t *testing.T) {
	cfg := testConfig()
	cfg.Settings.Theme = "does-not-exist"
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: cfg}, testStatic)
	resp, body := get(t, ts.URL+"/api/theme.css")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Require(t, strings.Contains(body, "#16171a"), "expected graphite fallback: ", body)
}

func TestThemeFallbackIgnoresBrokenOverride(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "themes", "graphite.yaml"), []byte("colors: {page: red}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir) // a cwd-relative fallback lookup would also hit the broken file
	ts := httptest.NewServer(New(newFakeEngine(), fakeStore{cfg: testConfig()}, dir, testStatic))
	t.Cleanup(ts.Close)
	resp, body := get(t, ts.URL+"/api/theme.css")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Require(t, strings.Contains(body, "--ez-page:#16171a"), body)
}

func TestDashboardIconFields(t *testing.T) {
	cfg := testConfig()
	cfg.Settings.IconStyle = "brand"
	cfg.Pages[0].Groups[0].Tiles[1].IconColor = "mono"
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: cfg}, testStatic)
	_, body := get(t, ts.URL+"/api/dashboard")
	testutil.Require(t, strings.Contains(body, `"icon_style":"brand"`), body)
	testutil.Require(t, strings.Contains(body, `"icon_color":"mono"`), body)
}

func TestDashboardDescription(t *testing.T) {
	cfg := testConfig()
	cfg.Pages[0].Groups[0].Tiles[1].Description = "Movies and shows"
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: cfg}, testStatic)
	_, body := get(t, ts.URL+"/api/dashboard")
	testutil.Require(t, strings.Contains(body, `"description":"Movies and shows"`), body)
	testutil.Eq(t, strings.Count(body, `"description"`), 1)
}

func TestDashboardDiscoveredMarker(t *testing.T) {
	cfg := testConfig()
	ref := config.ObjectRef{Provider: config.ProviderKubernetes, Kind: "ingress", Namespace: "media", Name: "jellyfin"}
	cfg.Pages[0].Groups[0].Tiles[1].Discovered = &ref
	cfg.Pages[0].Groups[0].Tiles[1].Stale = true
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: cfg}, testStatic)
	_, body := get(t, ts.URL+"/api/dashboard")
	testutil.Require(t, strings.Contains(body, `"discovered":"ingress media/jellyfin","stale":true`), body)
	testutil.Eq(t, strings.Count(body, `"discovered"`), 1)
	testutil.Eq(t, strings.Count(body, `"stale"`), 1)
}

func TestIconRoute(t *testing.T) {
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig()}, testStatic)
	resp, _ := get(t, ts.URL+"/api/icons/grafana")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Eq(t, resp.Header.Get("Content-Security-Policy"), "default-src 'none'; style-src 'unsafe-inline'")
	resp, _ = get(t, ts.URL+"/api/icons/does-not-exist-xyz")
	testutil.Eq(t, resp.StatusCode, 404)
}
