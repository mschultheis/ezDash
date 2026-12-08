package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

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

	for _, p := range []string{"/", "/kiosk/wand"} {
		resp, _ = get(t, ts.URL+p)
		testutil.Eq(t, resp.Header.Get("Cache-Control"), "no-cache")
	}
}
