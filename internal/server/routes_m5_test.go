package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestThemeRoute(t *testing.T) {
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig()}, testStatic)
	_, body := get(t, ts.URL+"/api/theme.css?name=daylight")
	testutil.Require(t, strings.Contains(body, "color-scheme:light"), body)
	resp, _ := get(t, ts.URL+"/api/theme.css?name=../x")
	testutil.Eq(t, resp.StatusCode, 400)
	resp, body = get(t, ts.URL+"/api/theme.css?name=nope")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Require(t, strings.Contains(body, "--ez-page:#16171a"), body)

	cfg := testConfig()
	cfg.Settings.ThemeLight = "daylight"
	ts = newTestServer(t, newFakeEngine(), fakeStore{cfg: cfg}, testStatic)
	_, body = get(t, ts.URL+"/api/theme.css")
	testutil.Require(t, strings.HasPrefix(body, ":root{"), body)
	testutil.Require(t, strings.Contains(body, "color-scheme:dark"), body)
	testutil.Require(t, strings.Contains(body, "@media (prefers-color-scheme: light){:root{"), body)
}

func TestCustomCSS(t *testing.T) {
	dir := t.TempDir()
	ts := httptest.NewServer(New(newFakeEngine(), fakeStore{cfg: testConfig()}, dir, testStatic))
	t.Cleanup(ts.Close)
	resp, body := get(t, ts.URL+"/api/custom.css")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Eq(t, body, "")
	testutil.Eq(t, resp.Header.Get("Content-Type"), "text/css; charset=utf-8")
	testutil.Eq(t, resp.Header.Get("Cache-Control"), "no-cache")

	testutil.Require(t, os.WriteFile(filepath.Join(dir, "custom.css"), []byte("body{margin:0}"), 0o644) == nil)
	_, body = get(t, ts.URL+"/api/custom.css")
	testutil.Eq(t, body, "body{margin:0}")

	testutil.Require(t, os.WriteFile(filepath.Join(dir, "custom.css"), []byte(strings.Repeat("a", 300<<10)), 0o644) == nil)
	_, body = get(t, ts.URL+"/api/custom.css")
	testutil.Eq(t, body, "")
}

func TestM5RoutesPublic(t *testing.T) {
	h := newAuthServer(t, fakeStore{cfg: testConfig()}, loginAuth(false))
	testutil.Eq(t, serve(h, "GET", "/api/dashboard", nil, "").Code, 401) // gate is on
	for _, p := range []string{"/api/theme.css", "/api/theme.css?name=daylight", "/api/custom.css"} {
		testutil.Eq(t, serve(h, "GET", p, nil, "").Code, 200)
	}
}

// brokenLightDir has a light theme file that fails validation.
func brokenLightDir(t *testing.T) string {
	dir := t.TempDir()
	testutil.Require(t, os.MkdirAll(filepath.Join(dir, "themes"), 0o755) == nil)
	testutil.Require(t, os.WriteFile(filepath.Join(dir, "themes", "daylight.yaml"), []byte("name: daylight\n"), 0o644) == nil)
	return dir
}

func TestThemeError(t *testing.T) {
	dir := brokenLightDir(t)
	cfg := testConfig()
	cfg.Settings.ThemeLight = "daylight"

	themeErr := func(h http.Handler, cookie *http.Cookie) any {
		var got map[string]any
		w := serve(h, "GET", "/api/dashboard", cookie, "")
		testutil.Eq(t, w.Code, 200)
		testutil.Require(t, json.Unmarshal(w.Body.Bytes(), &got) == nil)
		v, present := got["themeError"]
		testutil.Require(t, present, "themeError field missing")
		return v
	}

	// No sign-in configured: everybody sees it.
	h := New(newFakeEngine(), fakeStore{cfg: cfg}, dir, testStatic)
	v, _ := themeErr(h, nil).(string)
	testutil.Require(t, strings.Contains(v, "ezdash_theme"), v)

	// Sign-in configured: anonymous (public view) gets null, the editor sees it.
	a := New(newFakeEngine(), fakeStore{cfg: cfg}, dir, testStatic, WithAuth(newAuthService(t, &authEnv{cfg: loginAuth(true)})))
	testutil.Eq(t, themeErr(a, nil), nil)
	v, _ = themeErr(a, loginCookie(t, a)).(string)
	testutil.Require(t, strings.Contains(v, "ezdash_theme"), v)

	// A missing light theme counts too; a healthy pair gives null.
	cfg2 := testConfig()
	cfg2.Settings.ThemeLight = "nope"
	h = New(newFakeEngine(), fakeStore{cfg: cfg2}, t.TempDir(), testStatic)
	v, _ = themeErr(h, nil).(string)
	testutil.Require(t, strings.Contains(v, "nope"), v)
	cfg3 := testConfig()
	cfg3.Settings.ThemeLight = "daylight"
	h = New(newFakeEngine(), fakeStore{cfg: cfg3}, t.TempDir(), testStatic)
	testutil.Eq(t, themeErr(h, nil), nil)
}

func TestThemeErrorLoggedOnce(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	cfg := testConfig()
	cfg.Settings.ThemeLight = "daylight"
	h := New(newFakeEngine(), fakeStore{cfg: cfg}, brokenLightDir(t), testStatic, WithLogger(log))
	for i := 0; i < 3; i++ {
		testutil.Eq(t, serve(h, "GET", "/api/theme.css", nil, "").Code, 200)
		testutil.Eq(t, serve(h, "GET", "/api/dashboard", nil, "").Code, 200)
	}
	testutil.Eq(t, strings.Count(buf.String(), "level=ERROR"), 1)
}

// TestThemeNameOverrideNoLogFlood: the public ?name= override neither logs
// nor remembers unknown names, so it cannot flood the log or memory.
func TestThemeNameOverrideNoLogFlood(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	h := New(newFakeEngine(), fakeStore{cfg: testConfig()}, t.TempDir(), testStatic, WithLogger(log))
	testutil.Eq(t, serve(h, "GET", "/api/theme.css", nil, "").Code, 200)
	h.tmu.Lock()
	before := len(h.themeLast)
	h.tmu.Unlock()
	for i := 0; i < 100; i++ {
		w := serve(h, "GET", "/api/theme.css?name=unknown-"+strconv.Itoa(i), nil, "")
		testutil.Eq(t, w.Code, 200)
		testutil.Require(t, strings.Contains(w.Body.String(), "--ez-page:#16171a"), "graphite fallback")
	}
	h.tmu.Lock()
	after := len(h.themeLast)
	h.tmu.Unlock()
	testutil.Eq(t, after, before)
	testutil.Eq(t, strings.Count(buf.String(), "level=ERROR"), 0)
}

func TestStaticCacheHeaders(t *testing.T) {
	static := fstest.MapFS{
		"index.html":  {Data: []byte("<!doctype html><title>ezDash app</title>")},
		"sw.js":       {Data: []byte("self.addEventListener('fetch', () => {})")},
		"assets/a.js": {Data: []byte("console.log(1)")},
	}
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig()}, static)

	resp, body := get(t, ts.URL+"/sw.js")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Require(t, strings.Contains(body, "addEventListener"), body) // the file, not the SPA page
	testutil.Require(t, strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript"), resp.Header.Get("Content-Type"))
	testutil.Eq(t, resp.Header.Get("Cache-Control"), "no-cache")

	resp, _ = get(t, ts.URL+"/assets/a.js")
	testutil.Eq(t, resp.StatusCode, 200)
	testutil.Eq(t, resp.Header.Get("Cache-Control"), "public, max-age=31536000, immutable")

	for _, p := range []string{"/", "/kiosk/wand", "/kiosk/wand/"} {
		var body string
		resp, body = get(t, ts.URL+p)
		testutil.Eq(t, resp.StatusCode, 200)
		testutil.Eq(t, resp.Header.Get("Cache-Control"), "no-cache")
		testutil.Require(t, strings.Contains(body, "ezDash app"), p+": "+body) // the SPA page
	}
}

// kioskServer is an editor server with kiosk tokens enabled and a "rack"
// kiosk profile. log receives the server and auth log output.
func kioskServer(t *testing.T, cfg *config.AuthConfig, log *slog.Logger) (*Server, *auth.Service, string) {
	t.Helper()
	st, dir := newEditorStore(t)
	c := testConfig()
	c.Kiosks = map[string]config.Kiosk{"rack": {Name: "rack", Pages: []string{"Home"}}}
	var svc *auth.Service
	opts := []Option{WithEditor(st)}
	if log != nil {
		opts = append(opts, WithLogger(log))
	}
	file := filepath.Join(dir, ".ezdash", "kiosk-tokens.json")
	if cfg != nil {
		svc = newAuthService(t, &authEnv{cfg: cfg})
		testutil.Require(t, svc.EnableKiosk(file) == nil)
		opts = append(opts, WithAuth(svc))
	}
	return New(newFakeEngine(), fakeStore{cfg: c}, dir, testStatic, opts...), svc, file
}

type createdToken struct {
	ID, Name, Profile, Created, Token string
}

func createToken(t *testing.T, h http.Handler, c *http.Cookie, csrf, body string) createdToken {
	t.Helper()
	w := serve(h, "POST", "/api/editor/kiosk-tokens", c, body, "X-CSRF-Token", csrf)
	testutil.Eq(t, w.Code, 201)
	testutil.Eq(t, w.Header().Get("Cache-Control"), "no-store")
	var ct createdToken
	testutil.Require(t, json.Unmarshal(w.Body.Bytes(), &ct) == nil, w.Body.String())
	return ct
}

func kioskCookieFrom(t *testing.T, w interface{ Result() *http.Response }) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == "ezdash_kiosk" {
			return c
		}
	}
	t.Fatal("no kiosk cookie")
	return nil
}

func TestKioskRoutes(t *testing.T) {
	h, _, _ := kioskServer(t, loginAuth(false), nil)
	ed := loginCookie(t, h)
	csrf := csrfToken(t, h, ed)

	// Anonymous: 401; proxy viewer: 403.
	testutil.Eq(t, serve(h, "GET", "/api/editor/kiosk-tokens", nil, "").Code, 401)
	r := httptest.NewRequest("GET", "/api/editor/kiosk-tokens", nil)
	r.RemoteAddr = "10.1.1.1:1"
	r.Header.Set("Remote-User", "bob")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	testutil.Eq(t, w.Code, 403)

	// Editor without CSRF: 403.
	w = serve(h, "POST", "/api/editor/kiosk-tokens", ed, `{"name":"Rack","profile":"rack"}`)
	testutil.Eq(t, w.Code, 403)

	// Unknown profile: 422; bad name: 400.
	testutil.Eq(t, serve(h, "POST", "/api/editor/kiosk-tokens", ed, `{"name":"Rack","profile":"wall"}`, "X-CSRF-Token", csrf).Code, 422)
	testutil.Eq(t, serve(h, "POST", "/api/editor/kiosk-tokens", ed, `{"name":"","profile":"rack"}`, "X-CSRF-Token", csrf).Code, 400)

	ct := createToken(t, h, ed, csrf, `{"name":"Rack","profile":"rack"}`)
	testutil.Require(t, strings.HasPrefix(ct.Token, "ezk_") && len(ct.Token) == 47, ct)
	testutil.Eq(t, ct.Name, "Rack")
	testutil.Eq(t, ct.Profile, "rack")
	testutil.Require(t, ct.ID != "" && ct.Created != "", ct)

	w = serve(h, "GET", "/api/editor/kiosk-tokens", ed, "")
	testutil.Eq(t, w.Code, 200)
	testutil.Eq(t, w.Header().Get("Cache-Control"), "no-store")
	var list []map[string]any
	testutil.Require(t, json.Unmarshal(w.Body.Bytes(), &list) == nil, w.Body.String())
	testutil.Eq(t, len(list), 1)
	_, hasTok := list[0]["token"]
	_, hasHash := list[0]["hash"]
	testutil.Require(t, !hasTok && !hasHash && !strings.Contains(w.Body.String(), ct.Token), w.Body.String())
	testutil.Eq(t, list[0]["id"], ct.ID)

	// Kiosk sign-in: public, 204 + cookie; the kiosk is a viewer.
	w = serve(h, "POST", "/api/kiosk/session", nil, `{"token":"`+ct.Token+`"}`)
	testutil.Eq(t, w.Code, 204)
	kc := kioskCookieFrom(t, w)
	testutil.Eq(t, serve(h, "GET", "/api/dashboard", kc, "").Code, 200)
	testutil.Eq(t, serve(h, "GET", "/api/dashboard", nil, "").Code, 401)
	testutil.Eq(t, serve(h, "GET", "/api/editor/kiosk-tokens", kc, "").Code, 403)
	kcsrf := csrfToken(t, h, kc)
	testutil.Eq(t, serve(h, "POST", "/api/editor/tiles", kc, `{"tile":{},"pos":{"page":0,"group":0,"index":0},"version":"x"}`, "X-CSRF-Token", kcsrf).Code, 403)

	w = serve(h, "POST", "/api/kiosk/session", nil, `{"token":"ezk_wrong"}`)
	testutil.Eq(t, w.Code, 401)
	testutil.Require(t, strings.Contains(w.Body.String(), "invalid token"), w.Body.String())

	// Revoke.
	testutil.Eq(t, serve(h, "DELETE", "/api/editor/kiosk-tokens/"+ct.ID, ed, "", "Content-Type", "application/json").Code, 403) // no CSRF
	w = serve(h, "DELETE", "/api/editor/kiosk-tokens/"+ct.ID, ed, "", "Content-Type", "application/json", "X-CSRF-Token", csrf)
	testutil.Eq(t, w.Code, 204)
	testutil.Eq(t, serve(h, "DELETE", "/api/editor/kiosk-tokens/"+ct.ID, ed, "", "Content-Type", "application/json", "X-CSRF-Token", csrf).Code, 404)
	testutil.Eq(t, serve(h, "GET", "/api/dashboard", kc, "").Code, 401)

	// Without a configured sign-in the routes are locked.
	hn, _, _ := kioskServer(t, &config.AuthConfig{}, nil)
	testutil.Eq(t, serve(hn, "GET", "/api/editor/kiosk-tokens", nil, "").Code, 403)
	testutil.Eq(t, serve(hn, "POST", "/api/editor/kiosk-tokens", nil, `{"name":"Rack","profile":"rack"}`).Code, 403)
}

func TestKioskTokenNeverLogged(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	prev := slog.Default()
	slog.SetDefault(log)
	t.Cleanup(func() { slog.SetDefault(prev) })

	h, svc, file := kioskServer(t, loginAuth(false), log)
	ed := loginCookie(t, h)
	csrf := csrfToken(t, h, ed)
	ct := createToken(t, h, ed, csrf, `{"name":"Rack","profile":"rack"}`)
	testutil.Eq(t, serve(h, "POST", "/api/kiosk/session", nil, `{"token":"`+ct.Token+`"}`).Code, 204)
	testutil.Eq(t, serve(h, "POST", "/api/kiosk/session", nil, `{"token":"`+ct.Token[:46]+`x"}`).Code, 401)
	testutil.Eq(t, serve(h, "DELETE", "/api/editor/kiosk-tokens/"+ct.ID, ed, "", "Content-Type", "application/json", "X-CSRF-Token", csrf).Code, 204)

	// A broken store file on start.
	sum := sha256.Sum256([]byte(ct.Token))
	hash := hex.EncodeToString(sum[:])
	broken := `{"version":1,"tokens":[{"id":"zz","hash":"` + hash + `","token":"` + ct.Token + `"`
	testutil.Require(t, os.WriteFile(file, []byte(broken), 0o600) == nil)
	testutil.Require(t, svc.EnableKiosk(file) == nil)

	out := buf.String()
	testutil.Require(t, strings.Contains(out, "level=ERROR"), out)
	testutil.Require(t, !strings.Contains(out, ct.Token), out)
	testutil.Require(t, !strings.Contains(out, ct.Token[4:]), out)
	testutil.Require(t, !strings.Contains(out, hash), out)
}

func TestMetricsRoute(t *testing.T) {
	cfgWith := func(m config.Metrics) fakeStore {
		c := testConfig()
		c.Settings.Metrics = m
		return fakeStore{cfg: c}
	}
	type tc struct {
		name    string
		m       config.Metrics
		auth    *config.AuthConfig // nil: no auth service
		cookie  bool
		headers []string
		want    int
	}
	proxyOnly := &config.AuthConfig{Proxy: loginAuth(false).Proxy}
	cases := []tc{
		{name: "no auth", want: 200},
		{name: "auth mode none", auth: &config.AuthConfig{Mode: "none"}, want: 200},
		{name: "login anonymous", auth: loginAuth(false), want: 401},
		{name: "login valid session", auth: loginAuth(false), cookie: true, want: 200},
		{name: "proxy untrusted peer", auth: proxyOnly, headers: []string{"Remote-User", "alice"}, want: 401},
		{name: "login + public", m: config.Metrics{Public: true}, auth: loginAuth(false), want: 200},
		{name: "disabled", m: config.Metrics{Disabled: true}, want: 404},
		{name: "disabled wins over public", m: config.Metrics{Disabled: true, Public: true}, auth: loginAuth(false), want: 404},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := cfgWith(c.m)
			var h http.Handler = New(newFakeEngine(), st, t.TempDir(), testStatic)
			if c.auth != nil {
				h = newAuthServer(t, st, c.auth)
			}
			var cookie *http.Cookie
			if c.cookie {
				cookie = loginCookie(t, h)
			}
			w := serve(h, "GET", "/metrics", cookie, "", c.headers...)
			testutil.Eq(t, w.Code, c.want)
			if c.want == 200 {
				testutil.Require(t, strings.Contains(w.Body.String(), "ezdash_build_info"), w.Body.String())
				testutil.Eq(t, w.Header().Get("Cache-Control"), "no-store")
			}
			if c.want == 401 {
				testutil.Eq(t, strings.TrimSpace(w.Body.String()), `{"error":"login required"}`)
			}
		})
	}
}

func TestMetricsRouteTrustedProxyPeer(t *testing.T) {
	st := fakeStore{cfg: testConfig()}
	h := newAuthServer(t, st, &config.AuthConfig{Proxy: loginAuth(false).Proxy})
	r := newReq("GET", "/metrics", "10.1.2.3:4000", "Remote-User", "alice")
	w := record(h, r)
	testutil.Eq(t, w.Code, 200)
	testutil.Require(t, strings.Contains(w.Body.String(), "ezdash_build_info"), "no build info")
}

func TestMetricsRouteDegradedConfig(t *testing.T) {
	h := New(newFakeEngine(), fakeStore{err: http.ErrNotSupported}, t.TempDir(), testStatic)
	w := serve(h, "GET", "/metrics", nil, "")
	testutil.Eq(t, w.Code, 200)
	testutil.Require(t, strings.Contains(w.Body.String(), "ezdash_build_info"), "not the metrics body: ", w.Body.String())
}

func TestMetricsRouteAuthEdges(t *testing.T) {
	st := fakeStore{cfg: testConfig()}

	// HEAD is routed like GET and must not bypass the check.
	h := newAuthServer(t, st, loginAuth(false))
	testutil.Eq(t, serve(h, "HEAD", "/metrics", nil, "").Code, 401)

	// auth.public_view makes anonymous callers viewers (auth.anonymous), so
	// /metrics is open to them even though metrics.public is false.
	h = newAuthServer(t, st, loginAuth(true))
	w := serve(h, "GET", "/metrics", nil, "")
	testutil.Eq(t, w.Code, 200)
	testutil.Require(t, strings.Contains(w.Body.String(), "ezdash_build_info"), "no build info")

	// Degraded config and unknown auth settings fail closed.
	h = newAuthServer(t, fakeStore{err: http.ErrNotSupported}, nil)
	testutil.Eq(t, serve(h, "GET", "/metrics", nil, "").Code, 401)
}

func TestMetricsHandler(t *testing.T) {
	c := testConfig()
	h := MetricsHandler(fakeStore{cfg: c}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("m")) }))
	testutil.Eq(t, serve(h, "GET", "/metrics", nil, "").Code, 200)
	testutil.Eq(t, serve(h, "GET", "/healthz", nil, "").Code, 200)
	testutil.Eq(t, serve(h, "GET", "/", nil, "").Code, 404)
	testutil.Eq(t, serve(h, "GET", "/api/dashboard", nil, "").Code, 404)
	c.Settings.Metrics.Disabled = true
	testutil.Eq(t, serve(h, "GET", "/metrics", nil, "").Code, 404)
}

func newReq(method, target, remote string, headers ...string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r.RemoteAddr = remote
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	return r
}

func record(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// TestConfigErrorRedactedForKiosk: a kiosk display gets the same reduced
// configError as anonymous visitors, never the raw text.
func TestConfigErrorRedactedForKiosk(t *testing.T) {
	const detail = "dashboard.yaml: line 3: tile foo: unknown widget"
	svc := newAuthService(t, &authEnv{cfg: loginAuth(true)})
	testutil.Require(t, svc.EnableKiosk(filepath.Join(t.TempDir(), "kiosk-tokens.json")) == nil)
	h := New(newFakeEngine(), fakeStore{cfg: testConfig(), err: errors.New(detail)}, t.TempDir(), testStatic, WithAuth(svc))
	_, token, err := svc.CreateKioskToken("Rack", "rack")
	testutil.Require(t, err == nil, err)
	w := serve(h, "POST", "/api/kiosk/session", nil, `{"token":"`+token+`"}`)
	testutil.Eq(t, w.Code, 204)
	kc := kioskCookieFrom(t, w)
	w = serve(h, "GET", "/api/dashboard", kc, "")
	testutil.Eq(t, w.Code, 200)
	var d map[string]any
	testutil.Require(t, json.Unmarshal(w.Body.Bytes(), &d) == nil)
	testutil.Eq(t, d["configError"], "configuration invalid – see server log")
	testutil.Require(t, !strings.Contains(w.Body.String(), "unknown widget"), w.Body.String())
}
