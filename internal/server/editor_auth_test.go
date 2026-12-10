package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/editor"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

const editorTestDashboard = "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n          - id: lnk\n            title: L\n            widget: link\n            href: http://x\n"

// editorRoutes is one request per editor route (method, path, body).
var editorRoutes = [][3]string{
	{"GET", "/api/editor/schema", ""},
	{"GET", "/api/editor/files/dashboard.yaml", ""},
	{"PUT", "/api/editor/files/dashboard.yaml", `{"content":"","version":"x"}`},
	{"GET", "/api/editor/tiles/lnk", ""},
	{"PUT", "/api/editor/tiles/lnk", `{"tile":{},"version":"x"}`},
	{"DELETE", "/api/editor/tiles/lnk?version=x", ""},
	{"POST", "/api/editor/tiles", `{"tile":{},"pos":{"page":0,"group":0,"index":0},"version":"x"}`},
	{"POST", "/api/editor/tiles/lnk/move", `{"pos":{"page":0,"group":0,"index":0},"version":"x"}`},
	{"GET", "/api/editor/sources", ""},
	{"POST", "/api/editor/sources", `{"name":"a","source":{},"version":"x"}`},
	{"GET", "/api/editor/sources/vm", ""},
	{"PUT", "/api/editor/sources/vm", `{"source":{},"version":"x"}`},
	{"DELETE", "/api/editor/sources/vm?version=x", ""},
	{"GET", "/api/editor/history/dashboard.yaml", ""},
	{"GET", "/api/editor/history/dashboard.yaml/20260101T000000.000000000Z-0000000000000000", ""},
	{"POST", "/api/editor/history/dashboard.yaml/20260101T000000.000000000Z-0000000000000000/restore", `{"version":"x"}`},
	{"GET", "/api/editor/integrations", ""},
	{"POST", "/api/editor/test", `{"tile":{"widget":"link","title":"x","href":"https://home.example"}}`},
	{"GET", "/api/editor/unknown", ""},
}

func newEditorStore(t *testing.T) (*editor.Store, string) {
	t.Helper()
	dir := t.TempDir()
	for name, c := range map[string]string{
		"ezdash.yaml":    "title: Home\n",
		"sources.yaml":   "sources:\n  vm:\n    type: prometheus\n    url: http://vm:8428\n",
		"dashboard.yaml": editorTestDashboard,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: t.TempDir()}
	return editor.NewStore(dir, r, nil), dir
}

func newEditorServer(t *testing.T, cfg *config.AuthConfig) (*Server, string) {
	t.Helper()
	st, dir := newEditorStore(t)
	opts := []Option{WithEditor(st)}
	if cfg != nil {
		opts = append(opts, WithAuth(newAuthService(t, &authEnv{cfg: cfg})))
	}
	return New(newFakeEngine(), fakeStore{cfg: testConfig()}, dir, testStatic, opts...), dir
}

func csrfToken(t *testing.T, h http.Handler, c *http.Cookie) string {
	t.Helper()
	w := serve(h, "GET", "/api/auth/me", c, "")
	var me struct{ CSRF string }
	testutil.Require(t, json.Unmarshal(w.Body.Bytes(), &me) == nil && me.CSRF != "", w.Body.String())
	return me.CSRF
}

func TestEditorRequiresEditor(t *testing.T) {
	h, dir := newEditorServer(t, loginAuth(false))

	// Anonymous: 401 on every route.
	for _, rt := range editorRoutes {
		w := serve(h, rt[0], rt[1], nil, rt[2], "Content-Type", "application/json")
		testutil.Require(t, w.Code == 401, rt[0], " ", rt[1], " -> ", w.Code)
	}
	// Even with public_view the anonymous viewer may not edit or read.
	hp, _ := newEditorServer(t, loginAuth(true))
	for _, rt := range editorRoutes {
		w := serve(hp, rt[0], rt[1], nil, rt[2], "Content-Type", "application/json")
		testutil.Require(t, w.Code == 401, "public: ", rt[0], " ", rt[1], " -> ", w.Code)
	}

	// Proxy user without editor rights: 403, GETs included.
	for _, rt := range editorRoutes {
		r := httptest.NewRequest(rt[0], rt[1], strings.NewReader(rt[2]))
		r.RemoteAddr = "10.1.1.1:1"
		r.Header.Set("Remote-User", "bob")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		testutil.Require(t, w.Code == 403, "viewer: ", rt[0], " ", rt[1], " -> ", w.Code)
	}

	// Editor (login session).
	c := loginCookie(t, h)
	w := serve(h, "GET", "/api/editor/files/dashboard.yaml", c, "")
	testutil.Eq(t, w.Code, 200) // GET without CSRF is fine
	var f struct{ Content, Version string }
	testutil.Require(t, json.Unmarshal(w.Body.Bytes(), &f) == nil, w.Body.String())
	body := `{"content":` + strings.Replace(strings.TrimSpace(mustJSON(t, f.Content)), "title: L", "title: M", 1) + `,"version":"` + f.Version + `"}`

	w = serve(h, "PUT", "/api/editor/files/dashboard.yaml", c, body)
	testutil.Eq(t, w.Code, 403)
	testutil.Require(t, strings.Contains(w.Body.String(), "csrf"), w.Body.String())
	w = serve(h, "PUT", "/api/editor/files/dashboard.yaml", c, body, "X-CSRF-Token", "wrong")
	testutil.Eq(t, w.Code, 403)
	b, _ := os.ReadFile(filepath.Join(dir, "dashboard.yaml"))
	testutil.Eq(t, string(b), editorTestDashboard)

	tok := csrfToken(t, h, c)
	w = serve(h, "PUT", "/api/editor/files/dashboard.yaml", c, body, "X-CSRF-Token", tok)
	testutil.Eq(t, w.Code, 200)
	b, _ = os.ReadFile(filepath.Join(dir, "dashboard.yaml"))
	testutil.Require(t, strings.Contains(string(b), "title: M"), string(b))

	// Cross-site and non-JSON changes are refused before the handler runs.
	w = serve(h, "PUT", "/api/editor/files/dashboard.yaml", c, body, "X-CSRF-Token", tok, "Origin", "https://evil.example")
	testutil.Eq(t, w.Code, 403)
	w = serve(h, "DELETE", "/api/editor/tiles/lnk?version=x", c, "", "X-CSRF-Token", tok)
	testutil.Eq(t, w.Code, 415)

	// A proxy user listed as editor works too.
	cfg := loginAuth(false)
	cfg.Editors.Users = []string{"alice"}
	h2, _ := newEditorServer(t, cfg)
	r := httptest.NewRequest("GET", "/api/editor/sources", nil)
	r.RemoteAddr = "10.1.1.1:1"
	r.Header.Set("Remote-User", "alice")
	w = httptest.NewRecorder()
	h2.ServeHTTP(w, r)
	testutil.Eq(t, w.Code, 200)
	testutil.Eq(t, w.Header().Get("Cache-Control"), "no-store")
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEditorNoAuthLocked(t *testing.T) {
	cases := map[string]*config.AuthConfig{
		"no auth service": nil,
		"not configured":  {},
		"mode none":       {Mode: "none"},
	}
	for name, cfg := range cases {
		h, dir := newEditorServer(t, cfg)
		for _, rt := range editorRoutes {
			w := serve(h, rt[0], rt[1], nil, rt[2], "Content-Type", "application/json")
			testutil.Require(t, w.Code == 403, name, ": ", rt[0], " ", rt[1], " -> ", w.Code)
			testutil.Eq(t, strings.TrimSpace(w.Body.String()), `{"error":"editing requires sign-in"}`)
		}
		b, _ := os.ReadFile(filepath.Join(dir, "dashboard.yaml"))
		testutil.Eq(t, string(b), editorTestDashboard)
	}
}

func TestEditorNotEnabled(t *testing.T) {
	// Auth configured but no editor store: the routes do not exist.
	h := newAuthServer(t, fakeStore{cfg: testConfig()}, loginAuth(false))
	c := loginCookie(t, h)
	testutil.Eq(t, serve(h, "GET", "/api/editor/schema", c, "").Code, 404)
}

func TestEditorFileNameTraversal(t *testing.T) {
	h, _ := newEditorServer(t, loginAuth(false))
	c := loginCookie(t, h)
	for _, p := range []string{
		"/api/editor/files/..%2Fetc%2Fpasswd",
		"/api/editor/files/scripts%2Fx.sh",
		"/api/editor/files/..%2F..%2Fetc%2Fpasswd",
	} {
		w := serve(h, "GET", p, c, "")
		testutil.Require(t, w.Code == 404, p, " -> ", w.Code, " ", w.Body.String())
	}
	// Non-canonical spellings never reach a file outside the whitelist.
	for _, p := range []string{"/api/editor/files/../files/ezdash.yaml", "/api/editor/files/./ezdash.yaml"} {
		w := serve(h, "GET", p, c, "")
		testutil.Require(t, w.Code == 404 || w.Code == 301 || w.Code == 307, p, " -> ", w.Code)
	}
}

func TestTestEndpointViewerForbidden(t *testing.T) {
	h, _ := newEditorServer(t, loginAuth(false))
	for _, target := range []string{"/api/editor/test", "/api/editor/integrations"} {
		method, body := "POST", `{"tile":{"widget":"link","title":"x","href":"https://home.example"}}`
		if target == "/api/editor/integrations" {
			method, body = "GET", ""
		}
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.RemoteAddr = "10.1.1.1:1"
		r.Header.Set("Remote-User", "bob") // a viewer, not an editor
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		testutil.Eq(t, w.Code, http.StatusForbidden)
		testutil.Require(t, !strings.Contains(w.Body.String(), "steps"), w.Body.String())
	}

	// The editor gets the steps (a link tile has no values: no steps).
	c := loginCookie(t, h)
	w := serve(h, "POST", "/api/editor/test", c, `{"tile":{"widget":"link","title":"x","href":"https://home.example"}}`,
		"X-CSRF-Token", csrfToken(t, h, c))
	testutil.Eq(t, w.Code, 200)
	testutil.Eq(t, strings.TrimSpace(w.Body.String()), `{"steps":[]}`)
}

func TestTestEndpointKioskForbidden(t *testing.T) {
	h, _, _ := kioskServer(t, loginAuth(false), nil)
	ed := loginCookie(t, h)
	ct := createToken(t, h, ed, csrfToken(t, h, ed), `{"name":"Rack","profile":"rack"}`)
	w := serve(h, "POST", "/api/kiosk/session", nil, `{"token":"`+ct.Token+`"}`)
	testutil.Eq(t, w.Code, 204)
	kc := kioskCookieFrom(t, w)
	testutil.Eq(t, serve(h, "GET", "/api/editor/integrations", kc, "").Code, http.StatusForbidden)
	w = serve(h, "POST", "/api/editor/test", kc, `{"tile":{"widget":"link","title":"x","href":"https://home.example"}}`,
		"X-CSRF-Token", csrfToken(t, h, kc))
	testutil.Eq(t, w.Code, http.StatusForbidden)
	testutil.Require(t, !strings.Contains(w.Body.String(), "steps"), w.Body.String())
}
