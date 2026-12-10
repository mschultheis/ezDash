package templatetest

import (
	"io"
	"net/http"
	"strings"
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

func TestNginxProxyManager(t *testing.T) {
	for name, tc := range map[string]struct {
		file string
		want map[string]string
	}{
		"ok": {"nginx-proxy-manager/version-check.json", map[string]string{"Version": "v2.17.1", "Update available": "1"}},
		// NPM answers 200 with nulls when it cannot reach GitHub.
		"check failed": {"nginx-proxy-manager/version-check-failed.json", nil},
	} {
		t.Run(name, func(t *testing.T) {
			// Both endpoints are public: the tile sends no credentials.
			srv := newDocsFake(t, map[string]string{
				"/api/version/check": tc.file,
				"/api/":              "nginx-proxy-manager/api.json",
			}, headerIs("Authorization", ""), http.StatusForbidden, "")
			tl, srcs := load(t, "template: nginx-proxy-manager\nparams:\n  url: "+srv.URL+"\n", nil)
			got := values(t, tl, srcs)
			testutil.Eq(t, tl.Check.HTTP, srv.URL+"/api/")
			if tc.want != nil {
				eqMap(t, got, tc.want)
				testutil.Eq(t, statusOf(t, tl, "Update available", 1), "warn")
				return
			}
			// current: null is no value (an empty row), not an error.
			eqMap(t, got, map[string]string{"Version": "", "Update available": "0"})
		})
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
