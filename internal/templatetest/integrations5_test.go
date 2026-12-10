package templatetest

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

// The templates in this file are written from the services' API
// documentation only (meta.verified: docs). The fixtures follow the
// documented response shapes; the tests pin the exact requests.

// docsFake serves fixtures keyed by "path?rawquery" (exact match, "path" alone
// when the request has no query). auth decides whether a request is
// authorised; a rejected request gets denyStatus with the body denyFile ("" =
// a plain text body). Every request URL is recorded.
type docsFake struct {
	*httptest.Server
	mu   sync.Mutex
	urls []string
}

func newDocsFake(t *testing.T, routes map[string]string, auth func(*http.Request) bool, denyStatus int, denyFile string) *docsFake {
	t.Helper()
	f := &docsFake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Path
		if r.URL.RawQuery != "" {
			key += "?" + r.URL.RawQuery
		}
		f.mu.Lock()
		f.urls = append(f.urls, key)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if !auth(r) {
			w.WriteHeader(denyStatus)
			if denyFile != "" {
				data, _ := os.ReadFile(filepath.Join("testdata", denyFile))
				_, _ = w.Write(data)
			}
			return
		}
		file, ok := routes[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *docsFake) requested() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.urls...)
}

func headerIs(name, value string) func(*http.Request) bool {
	return func(r *http.Request) bool { return r.Header.Get(name) == value }
}

// allErr checks that every value is exactly want and that no value contains
// one of secrets.
func allErr(t *testing.T, got map[string]string, n int, want string, secrets ...string) {
	t.Helper()
	if len(got) != n {
		t.Fatalf("values = %v, want %d entries", got, n)
	}
	for l, v := range got {
		if v != want {
			t.Errorf("%s = %q, want %q", l, v, want)
		}
		for _, s := range secrets {
			if strings.Contains(v, s) {
				t.Errorf("%s leaks a secret: %q", l, v)
			}
		}
	}
}

func TestQBittorrent(t *testing.T) {
	routes := map[string]string{
		"/api/v2/transfer/info":                    "qbittorrent/transfer-info.json",
		"/api/v2/torrents/info?filter=downloading": "qbittorrent/torrents-downloading.json",
		"/api/v2/torrents/info?filter=active":      "qbittorrent/torrents-active.json",
	}
	want := map[string]string{"Download": "2500000", "Upload": "125000", "Downloading": "2", "Active": "3"}

	// API key as a bearer token (WebAPI 2.17 answers a wrong key with 401).
	srv := newDocsFake(t, routes, headerIs("Authorization", "Bearer "+goodToken), http.StatusUnauthorized, "")
	tile := "template: qbittorrent\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_QBT}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_QBT": goodToken})
	eqMap(t, values(t, tl, srcs), want)
	testutil.Eq(t, tl.Values[0].Unit, "B/s")

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_QBT": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)

	// Before WebAPI 2.17 a rejected request on an API endpoint is a 403.
	old := newDocsFake(t, routes, headerIs("Authorization", "Bearer "+goodToken), http.StatusForbidden, "")
	tl, srcs = load(t, "template: qbittorrent\nparams:\n  url: "+old.URL+"\n  api_key: \"${EZDASH_SECRET_QBT}\"\n",
		map[string]string{"EZDASH_SECRET_QBT": badToken})
	allErr(t, values(t, tl, srcs), 4, "error: HTTP 403: token lacks permission", badToken, goodToken)
	if !strings.Contains(tl.Hints["forbidden"], "API key") || !strings.Contains(tl.Hints["auth"], "whitelist") {
		t.Errorf("hints = %v", tl.Hints)
	}

	// Without api_key no Authorization header is sent (IP whitelist bypass).
	open := newDocsFake(t, routes, headerIs("Authorization", ""), http.StatusForbidden, "")
	tl, srcs = load(t, "template: qbittorrent\nparams:\n  url: "+open.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), want)
}

func TestSABnzbd(t *testing.T) {
	key := "apikey=" + goodToken
	srv := newDocsFake(t, map[string]string{
		"/api?output=json&" + key + "&mode=queue&limit=1": "sabnzbd/queue.json",
		"/api?output=json&" + key + "&mode=server_stats":  "sabnzbd/server-stats.json",
	}, func(r *http.Request) bool { return r.URL.Query().Get("apikey") == goodToken }, http.StatusOK, "sabnzbd/error.json")
	tile := "template: sabnzbd\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_SAB}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_SAB": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Speed": "1296.02", "Queue": "2", "Left": "1271.58", "Today": "2352634799"})
	if len(srv.requested()) != 2 {
		t.Errorf("requests = %q, want 2 (queue fetched once)", srv.requested())
	}

	// The documentation names the error text ("API Key Incorrect") but not
	// the status or the JSON shape. Here the fake answers 200 with an error
	// object: the values are empty (no_value), and nothing leaks the key.
	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_SAB": badToken})
	got := values(t, tl, srcs)
	testutil.Eq(t, len(got), 4)
	for l, v := range got {
		if !strings.HasPrefix(v, "error: ") || !strings.Contains(v, "matched nothing") || strings.Contains(v, "apikey") ||
			strings.Contains(v, badToken) || strings.Contains(v, goodToken) {
			t.Errorf("%s = %q, want a no_value error without the key", l, v)
		}
	}
	if !strings.Contains(tl.Hints["no_value"], "NZB key") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestTautulli(t *testing.T) {
	srv := newDocsFake(t, map[string]string{
		"/api/v2?cmd=get_activity":  "tautulli/activity.json",
		"/api/v2?cmd=server_status": "tautulli/server-status.json",
	}, headerIs("X-Api-Key", goodToken), http.StatusUnauthorized, "")
	tile := "template: tautulli\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_TAUTULLI}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_TAUTULLI": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Streams": "1", "Direct play": "1", "Transcodes": "0", "Plex connected": "1"})
	testutil.Eq(t, statusOf(t, tl, "Plex connected", 1), "ok")
	testutil.Eq(t, statusOf(t, tl, "Plex connected", 0), "error")
	for _, u := range srv.requested() {
		if strings.Contains(u, "apikey") {
			t.Errorf("key sent in the query: %q", u)
		}
	}

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_TAUTULLI": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestProwlarr(t *testing.T) {
	srv := newDocsFake(t, map[string]string{
		"/api/v1/indexer":       "prowlarr/indexer.json",
		"/api/v1/indexerstatus": "prowlarr/indexerstatus.json",
		"/api/v1/health":        "prowlarr/health.json",
		"/api/v1/system/status": "prowlarr/status.json",
	}, headerIs("X-Api-Key", goodToken), http.StatusUnauthorized, "")
	tile := "template: prowlarr\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_PROWLARR}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_PROWLARR": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Indexers": "2", "Failing": "1", "Health issues": "2", "Version": "3.1.0.5799"})
	testutil.Eq(t, statusOf(t, tl, "Failing", 1), "warn")
	testutil.Eq(t, statusOf(t, tl, "Failing", 0), "ok")

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_PROWLARR": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestSeerr(t *testing.T) {
	for name, countFile := range map[string]string{
		"seerr":     "seerr/request-count.json",
		"overseerr": "seerr/request-count-overseerr.json", // no "completed"
	} {
		t.Run(name, func(t *testing.T) {
			// Seerr answers a missing or wrong key with 403 (the status
			// endpoint is public, but the tile still sends the key).
			srv := newDocsFake(t, map[string]string{
				"/api/v1/request/count": countFile,
				"/api/v1/issue/count":   "seerr/issue-count.json",
				"/api/v1/status":        "seerr/status.json",
			}, func(r *http.Request) bool {
				return r.URL.Path == "/api/v1/status" || r.Header.Get("X-Api-Key") == goodToken
			}, http.StatusForbidden, "seerr/forbidden.json")
			tile := "template: seerr\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_SEERR}\"\n"
			tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_SEERR": goodToken})
			eqMap(t, values(t, tl, srcs), map[string]string{"Pending": "3", "Processing": "2", "Open issues": "1", "Version": "3.5.2"})
			testutil.Eq(t, statusOf(t, tl, "Pending", 3), "warn")

			tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_SEERR": badToken})
			got := values(t, tl, srcs)
			testutil.Eq(t, got["Version"], "3.5.2")
			delete(got, "Version")
			allErr(t, got, 3, "error: HTTP 403: token lacks permission", badToken, goodToken)
			if !strings.Contains(tl.Hints["forbidden"], "API Key") {
				t.Errorf("hints = %v", tl.Hints)
			}
		})
	}
}

func TestHealthchecks(t *testing.T) {
	srv := newDocsFake(t, map[string]string{
		"/api/v3/checks/": "healthchecks/checks.json",
	}, headerIs("X-Api-Key", goodToken), http.StatusUnauthorized, "")
	tile := "template: healthchecks\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_HC}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_HC": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Up": "1", "Down": "1", "Grace": "1", "Checks": "5"})
	testutil.Eq(t, statusOf(t, tl, "Down", 1), "error")
	testutil.Eq(t, statusOf(t, tl, "Grace", 1), "warn")
	testutil.Eq(t, len(srv.requested()), 1)

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_HC": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestGitea(t *testing.T) {
	// One template for Gitea and Forgejo: both document the same schemas for
	// these endpoints and accept "Authorization: token <token>".
	srv := newDocsFake(t, map[string]string{
		"/api/v1/notifications/new": "gitea/notifications-new.json",
		"/api/v1/version":           "gitea/version.json",
	}, headerIs("Authorization", "token "+goodToken), http.StatusUnauthorized, "")
	tile := "template: gitea\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_GITEA}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_GITEA": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Notifications": "3", "Version": "28.4.0"})
	testutil.Eq(t, statusOf(t, tl, "Notifications", 3), "warn")

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_GITEA": badToken})
	allUnauthorized(t, values(t, tl, srcs), 2, badToken, goodToken)
	if !strings.Contains(tl.Hints["forbidden"], "read:notification") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestAuthentik(t *testing.T) {
	srv := newDocsFake(t, map[string]string{
		"/api/v3/admin/version/":      "authentik/version.json",
		"/api/v3/tasks/workers/":      "authentik/workers.json",
		"/api/v3/tasks/tasks/status/": "authentik/tasks-status.json",
	}, headerIs("Authorization", "Bearer "+goodToken), http.StatusForbidden, "authentik/unauthorized.json")
	tile := "template: authentik\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_AK}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_AK": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Version": "2026.11.0", "Update available": "1", "Workers": "2", "Failed tasks": "2"})
	testutil.Eq(t, statusOf(t, tl, "Update available", 1), "warn")
	testutil.Eq(t, statusOf(t, tl, "Workers", 0), "error")
	testutil.Eq(t, statusOf(t, tl, "Workers", 1), "ok")
	testutil.Eq(t, statusOf(t, tl, "Failed tasks", 2), "warn")

	// authentik answers a bad token with 403 and {"detail": ...}.
	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_AK": badToken})
	allErr(t, values(t, tl, srcs), 4, "error: HTTP 403: token lacks permission", badToken, goodToken)
	if !strings.Contains(tl.Hints["forbidden"], "view_system_info") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestGlancesHost(t *testing.T) {
	for _, api := range []string{"5", "4"} {
		t.Run("api"+api, func(t *testing.T) {
			routes := map[string]string{}
			for _, p := range []string{"cpu", "mem", "load"} {
				routes["/api/"+api+"/"+p] = "glances/v" + api + "-" + p + ".json"
			}
			want := map[string]map[string]string{
				"5": {"CPU": "2.6", "RAM": "54.5", "Load": "0.43701171875"},
				"4": {"CPU": "5.6", "RAM": "59.1", "Load": "0.189453125"},
			}[api]
			extra := ""
			if api == "4" {
				extra = "  api: \"4\"\n"
			}

			// Password protected: basic auth with the default user glances.
			basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("glances:"+goodToken))
			srv := newDocsFake(t, routes, headerIs("Authorization", basic), http.StatusUnauthorized, "")
			tile := "template: host-glances\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_GL}\"\n" + extra
			tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_GL": goodToken})
			eqMap(t, values(t, tl, srcs), want)
			testutil.Eq(t, tl.Widget, "stat")
			testutil.Eq(t, tl.Sparkline, true)

			tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_GL": badToken})
			allUnauthorized(t, values(t, tl, srcs), 3, badToken, goodToken)

			// Open Glances (the default): no password needed.
			open := newDocsFake(t, routes, func(*http.Request) bool { return true }, http.StatusUnauthorized, "")
			tl, srcs = load(t, "template: host-glances\nparams:\n  url: "+open.URL+"\n"+extra, nil)
			eqMap(t, values(t, tl, srcs), want)
		})
	}
}

func TestSpeedtestTracker(t *testing.T) {
	srv := newDocsFake(t, map[string]string{
		"/api/v1/results/latest": "speedtest-tracker/latest.json",
	}, func(r *http.Request) bool {
		// The API requires Accept: application/json (406 otherwise).
		return r.Header.Get("Authorization") == "Bearer "+goodToken && r.Header.Get("Accept") == "application/json"
	}, http.StatusUnauthorized, "speedtest-tracker/unauthenticated.json")
	tile := "template: speedtest-tracker\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_ST}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_ST": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Download": "937500000", "Upload": "35000000", "Ping": "12.345", "Healthy": "1"})
	testutil.Eq(t, tl.Values[0].Unit, "bit/s")
	testutil.Eq(t, statusOf(t, tl, "Healthy", 0), "error")
	testutil.Eq(t, len(srv.requested()), 1)

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_ST": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}
