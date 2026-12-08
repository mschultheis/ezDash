package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
