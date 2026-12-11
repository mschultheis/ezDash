package templatetest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

// The templates in this file are written from the services' documentation
// and source code (meta.verified: docs or source). The fixtures follow the
// response shapes in the docs and the code; the tests pin the exact requests.
// newDocsFake and allErr are in integrations5_test.go.

func TestHeadscale(t *testing.T) {
	srv := newDocsFake(t, map[string]string{
		"/api/v1/node": "headscale/nodes.json",
		"/api/v1/user": "headscale/users.json",
		"/version":     "headscale/version.json",
	}, func(r *http.Request) bool {
		// /version is public; the API answers a bad key with 401 "Unauthorized".
		return r.URL.Path == "/version" || r.Header.Get("Authorization") == "Bearer "+goodToken
	}, http.StatusUnauthorized, "")
	tile := "template: headscale\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_HS}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_HS": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Nodes": "3", "Online": "2", "Users": "2", "Version": "v0.29.8"})
	testutil.Eq(t, len(srv.requested()), 3)

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_HS": badToken})
	got := values(t, tl, srcs)
	testutil.Eq(t, got["Version"], "v0.29.8")
	delete(got, "Version")
	allUnauthorized(t, got, 3, badToken, goodToken)
	if !strings.Contains(tl.Hints["auth"], "apikeys create") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestKomodo(t *testing.T) {
	// Read calls are POST /read/<Request> with a JSON body and both key headers.
	auth := func(r *http.Request) bool {
		body, _ := io.ReadAll(r.Body)
		return r.Method == http.MethodPost && string(body) == "{}" &&
			strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") &&
			r.Header.Get("X-Api-Key") == "K-"+goodToken && r.Header.Get("X-Api-Secret") == "S-"+goodToken
	}
	srv := newDocsFake(t, map[string]string{
		"/read/GetServersSummary": "komodo/servers-summary.json",
		"/read/GetStacksSummary":  "komodo/stacks-summary.json",
	}, auth, http.StatusUnauthorized, "komodo/unauthorized.json")
	tile := "template: komodo\nparams:\n  url: " + srv.URL +
		"\n  api_key: \"${EZDASH_SECRET_KOMODO_KEY}\"\n  api_secret: \"${EZDASH_SECRET_KOMODO_SECRET}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_KOMODO_KEY": "K-" + goodToken, "EZDASH_SECRET_KOMODO_SECRET": "S-" + goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Servers healthy": "2", "Servers unhealthy": "1", "Stacks running": "5", "Stacks unhealthy": "1"})
	testutil.Eq(t, statusOf(t, tl, "Servers unhealthy", 1), "error")
	testutil.Eq(t, statusOf(t, tl, "Stacks unhealthy", 1), "warn")
	testutil.Eq(t, len(srv.requested()), 2)

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_KOMODO_KEY": "K-" + goodToken, "EZDASH_SECRET_KOMODO_SECRET": "S-" + badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestCaddy(t *testing.T) {
	routes := map[string]string{"/metrics": "caddy/metrics.txt"}
	want := map[string]string{"Upstreams healthy": "2", "Upstreams unhealthy": "1", "Last reload OK": "1"}

	// The admin API has no authentication of its own.
	open := newDocsFake(t, routes, headerIs("Authorization", ""), http.StatusUnauthorized, "")
	tl, srcs := load(t, "template: caddy\nparams:\n  url: "+open.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), want)
	testutil.Eq(t, statusOf(t, tl, "Upstreams unhealthy", 1), "error")
	testutil.Eq(t, statusOf(t, tl, "Last reload OK", 0), "error")
	testutil.Eq(t, statusOf(t, tl, "Last reload OK", 1), "ok")
	testutil.Eq(t, len(open.requested()), 1)

	// A metrics handler on a site, behind basic auth, at another path.
	basic := "Basic dXNlcjpwYXNz"
	site := newDocsFake(t, map[string]string{"/caddy/metrics": "caddy/metrics.txt"}, headerIs("Authorization", basic), http.StatusUnauthorized, "")
	tile := "template: caddy\nparams:\n  url: " + site.URL + "\n  path: /caddy/metrics\n  authorization: \"${EZDASH_SECRET_CADDY}\"\n"
	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_CADDY": basic})
	eqMap(t, values(t, tl, srcs), want)

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_CADDY": "Basic " + badToken})
	allUnauthorized(t, values(t, tl, srcs), 3, badToken)

	// The admin API rejects a Host it does not listen on with 403.
	host := newDocsFake(t, routes, func(*http.Request) bool { return false }, http.StatusForbidden, "")
	tl, srcs = load(t, "template: caddy\nparams:\n  url: "+host.URL+"\n", nil)
	allErr(t, values(t, tl, srcs), 3, "error: HTTP 403: token lacks permission")
	if !strings.Contains(tl.Hints["forbidden"], "Host") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestCloudflared(t *testing.T) {
	srv := newDocsFake(t, map[string]string{
		"/metrics": "cloudflared/metrics.txt",
	}, func(*http.Request) bool { return true }, http.StatusUnauthorized, "")
	tl, srcs := load(t, "template: cloudflared\nparams:\n  url: "+srv.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"Connections": "4", "Requests": "15237", "Request errors": "7", "Version": "2026.12.0"})
	testutil.Eq(t, statusOf(t, tl, "Connections", 0), "error")
	testutil.Eq(t, statusOf(t, tl, "Connections", 4), "ok")
	testutil.Eq(t, tl.Check.HTTP, srv.URL+"/ready")
	testutil.Eq(t, len(srv.requested()), 1)
}

func TestCloudflareTunnels(t *testing.T) {
	const account = "0123456789abcdef0123456789abcdef"
	path := "/client/v4/accounts/" + account + "/cfd_tunnel?is_deleted=false&per_page=1000"
	srv := newDocsFake(t, map[string]string{path: "cloudflare-tunnels/tunnels.json"},
		headerIs("Authorization", "Bearer "+goodToken), http.StatusForbidden, "cloudflare-tunnels/error.json")
	tile := "template: cloudflare-tunnels\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_CF}\"\n  account_id: " + account + "\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_CF": goodToken})
	// The inactive tunnel (never run) counts only in the total.
	eqMap(t, values(t, tl, srcs), map[string]string{"Healthy": "1", "Degraded": "1", "Down": "1", "Tunnels": "4"})
	testutil.Eq(t, statusOf(t, tl, "Degraded", 1), "warn")
	testutil.Eq(t, statusOf(t, tl, "Down", 1), "error")
	testutil.Eq(t, srv.requested(), []string{path})

	// The error status for a bad token is not documented; the API is commonly
	// seen to answer 403 with error code 10000.
	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_CF": badToken})
	allErr(t, values(t, tl, srcs), 4, "error: HTTP 403: token lacks permission", badToken, goodToken)
	if !strings.Contains(tl.Hints["forbidden"], "cloudflared Read") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

// loginFake serves a JSON login at loginPath: the body must contain
// wantBody, else it answers loginDeny with loginDenyFile; on success it
// answers loginFile. Every other path needs "Authorization: Bearer <tok>"
// (else queryDeny with queryDenyFile) unless public; it answers from routes.
type loginFake struct {
	*httptest.Server
	mu     sync.Mutex
	logins int
}

func newLoginFake(t *testing.T, loginPath, wantBody, loginFile string, loginDeny int, loginDenyFile string,
	tok string, queryDeny int, queryDenyFile string, public map[string]bool, routes map[string]string) *loginFake {
	t.Helper()
	f := &loginFake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		write := func(status int, file string) {
			w.WriteHeader(status)
			if file != "" {
				data, _ := os.ReadFile(filepath.Join("testdata", file))
				_, _ = w.Write(data)
			}
		}
		if r.URL.Path == loginPath {
			f.mu.Lock()
			f.logins++
			f.mu.Unlock()
			body, _ := io.ReadAll(r.Body)
			if r.Method != http.MethodPost || string(body) != wantBody {
				write(loginDeny, loginDenyFile)
				return
			}
			write(http.StatusOK, loginFile)
			return
		}
		if !public[r.URL.Path] && r.Header.Get("Authorization") != "Bearer "+tok {
			write(queryDeny, queryDenyFile)
			return
		}
		file, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		write(http.StatusOK, file)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *loginFake) loginCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.logins
}

func TestNginxProxyManager(t *testing.T) {
	const tok = "eyJhbGciOiJSUzUxMiIsInR5cCI6IkpXVCJ9.e30.fixture-session"
	srv := func(t *testing.T, versionFile string) *loginFake {
		// Login: POST /api/tokens {identity, secret}; a wrong password is a 400.
		// Without "Bearer <token>" the API answers 403 "Permission Denied".
		return newLoginFake(t, "/api/tokens", `{"identity":"dash@home.example","secret":"`+goodToken+`"}`,
			"nginx-proxy-manager/login.json", http.StatusBadRequest, "nginx-proxy-manager/invalid-auth.json",
			tok, http.StatusForbidden, "", map[string]bool{"/api/version/check": true, "/api/": true},
			map[string]string{
				"/api/reports/hosts":     "nginx-proxy-manager/reports-hosts.json",
				"/api/nginx/proxy-hosts": "nginx-proxy-manager/proxy-hosts.json",
				"/api/version/check":     versionFile,
			})
	}
	tile := func(url string) string {
		return "template: nginx-proxy-manager\nparams:\n  url: " + url +
			"\n  email: dash@home.example\n  password: \"${EZDASH_SECRET_NPM}\"\n"
	}

	s := srv(t, "nginx-proxy-manager/version-check.json")
	tl, srcs := load(t, tile(s.URL), map[string]string{"EZDASH_SECRET_NPM": goodToken})
	// The disabled host without nginx_online is not counted as offline.
	eqMap(t, values(t, tl, srcs), map[string]string{"Proxy hosts": "3", "Hosts offline": "1", "Version": "v2.17.1", "Update available": "1"})
	testutil.Eq(t, statusOf(t, tl, "Hosts offline", 1), "error")
	testutil.Eq(t, statusOf(t, tl, "Update available", 1), "warn")
	testutil.Eq(t, tl.Check.HTTP, s.URL+"/api/")
	testutil.Eq(t, s.loginCount(), 1)

	// NPM answers 200 with nulls when it cannot reach GitHub: an empty row.
	s = srv(t, "nginx-proxy-manager/version-check-failed.json")
	tl, srcs = load(t, tile(s.URL), map[string]string{"EZDASH_SECRET_NPM": goodToken})
	got := values(t, tl, srcs)
	testutil.Eq(t, got["Version"], "")
	testutil.Eq(t, got["Update available"], "0")

	// A wrong password fails the login (class login) without leaking it.
	tl, srcs = load(t, tile(s.URL), map[string]string{"EZDASH_SECRET_NPM": badToken})
	for l, v := range values(t, tl, srcs) {
		if !strings.Contains(v, "login failed: HTTP 400") || strings.Contains(v, badToken) || strings.Contains(v, goodToken) {
			t.Errorf("%s = %q, want a login error without the password", l, v)
		}
	}
	if !strings.Contains(tl.Hints["login"], "two-factor") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestHomebridge(t *testing.T) {
	const tok = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.e30.fixture-session"
	// Login: POST /api/auth/login {username, password}; a wrong password is
	// a 403, a query without "Bearer <token>" a 401.
	s := newLoginFake(t, "/api/auth/login", `{"username":"dash","password":"`+goodToken+`"}`,
		"homebridge/login.json", http.StatusForbidden, "homebridge/forbidden.json",
		tok, http.StatusUnauthorized, "", nil, map[string]string{
			"/api/status/homebridge":               "homebridge/status.json",
			"/api/status/cpu":                      "homebridge/cpu.json",
			"/api/plugins":                         "homebridge/plugins.json",
			"/api/status/homebridge/child-bridges": "homebridge/child-bridges.json",
		})
	tile := "template: homebridge\nparams:\n  url: " + s.URL + "\n  user: dash\n  password: \"${EZDASH_SECRET_HB}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_HB": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Status": "ok", "CPU": "12.34", "Plugin updates": "1", "Child bridges down": "1"})
	testutil.Eq(t, statusOf(t, tl, "Plugin updates", 1), "warn")
	testutil.Eq(t, statusOf(t, tl, "Child bridges down", 1), "error")
	testutil.Eq(t, s.loginCount(), 1)

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_HB": badToken})
	for l, v := range values(t, tl, srcs) {
		if !strings.Contains(v, "login failed: HTTP 403") || strings.Contains(v, badToken) || strings.Contains(v, goodToken) {
			t.Errorf("%s = %q, want a login error without the password", l, v)
		}
	}
	if !strings.Contains(tl.Hints["login"], "two-factor") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestNtfy(t *testing.T) {
	// /v1/health and /v1/stats are public, also with auth-default-access deny-all.
	srv := newDocsFake(t, map[string]string{
		"/v1/health": "ntfy/health.json",
		"/v1/stats":  "ntfy/stats.json",
	}, headerIs("Authorization", ""), http.StatusUnauthorized, "")
	tl, srcs := load(t, "template: ntfy\nparams:\n  url: "+srv.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"Healthy": "1", "Messages": "128734", "Rate": "0.0833"})
	testutil.Eq(t, statusOf(t, tl, "Healthy", 0), "error")
	testutil.Eq(t, statusOf(t, tl, "Healthy", 1), "ok")
	testutil.Eq(t, len(srv.requested()), 2)
}
