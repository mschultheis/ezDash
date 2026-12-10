package templatetest

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortainer(t *testing.T) {
	hdr := map[string]string{"X-API-Key": goodToken}
	srv := fake(t, map[string]fakeRoute{
		"/api/endpoints":               {File: "portainer/endpoints.json", WantHeader: hdr},
		"/api/endpoints/3/docker/info": {File: "portainer/info.json", WantHeader: hdr},
	})
	tile := "template: portainer\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_PT}\"\n  endpoint_id: \"3\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_PT": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Environments": "2", "Containers": "5", "Running": "2", "Stopped": "2", "Paused": "1"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_PT": badToken})
	allUnauthorized(t, values(t, tl, srcs), 5, badToken, goodToken)
}

func TestPortainerHint(t *testing.T) {
	tl, _ := load(t, "template: portainer\nparams:\n  url: https://pt.home.example:9443\n  token: \"${EZDASH_SECRET_PT}\"\n",
		map[string]string{"EZDASH_SECRET_PT": "t"})
	if !strings.Contains(tl.Hints["auth"], "Access tokens") || !strings.Contains(tl.Hints["not_found"], "endpoint_id") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestNextcloud(t *testing.T) {
	hdr := map[string]string{"NC-Token": goodToken, "OCS-APIRequest": "true"}
	srv := fake(t, map[string]fakeRoute{
		"/ocs/v2.php/apps/serverinfo/api/v1/info": {File: "nextcloud/info.json", WantHeader: hdr, WantQuery: "format=json"},
	})
	tile := "template: nextcloud\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_NC}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_NC": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Users": "7", "Files": "48213", "Shares": "12", "Active (24 h)": "3", "Version": "30.0.4.1"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_NC": badToken})
	allUnauthorized(t, values(t, tl, srcs), 5, badToken, goodToken)
}

func TestNextcloudHint(t *testing.T) {
	tl, _ := load(t, "template: nextcloud\nparams:\n  url: https://nc.home.example\n  token: \"${EZDASH_SECRET_NC}\"\n",
		map[string]string{"EZDASH_SECRET_NC": "t"})
	if !strings.Contains(tl.Hints["auth"], "serverinfo token") || !strings.Contains(tl.Hints["not_found"], "sub path") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestImmich(t *testing.T) {
	hdr := map[string]string{"x-api-key": goodToken}
	srv := fake(t, map[string]fakeRoute{"/api/server/statistics": {File: "immich/statistics.json", WantHeader: hdr}})
	tile := "template: immich\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_IM}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_IM": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Photos": "18342", "Videos": "412", "Storage used": "96547330048"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_IM": badToken})
	allUnauthorized(t, values(t, tl, srcs), 3, badToken, goodToken)
}

func TestImmichHint(t *testing.T) {
	tl, _ := load(t, "template: immich\nparams:\n  url: http://im.home.example:2283\n  api_key: \"${EZDASH_SECRET_IM}\"\n",
		map[string]string{"EZDASH_SECRET_IM": "k"})
	if !strings.Contains(tl.Hints["auth"], "administrator") || !strings.Contains(tl.Hints["not_found"], "/api") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestSonarr(t *testing.T) {
	hdr := map[string]string{"X-Api-Key": goodToken}
	srv := fake(t, map[string]fakeRoute{
		"/api/v3/queue":          {File: "sonarr/queue.json", WantHeader: hdr, WantQuery: "page=1&pageSize=1"},
		"/api/v3/wanted/missing": {File: "sonarr/missing.json", WantHeader: hdr, WantQuery: "page=1&pageSize=1"},
		"/api/v3/series":         {File: "sonarr/series.json", WantHeader: hdr},
		"/api/v3/health":         {File: "sonarr/health.json", WantHeader: hdr},
	})
	tile := "template: sonarr\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_SONARR}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_SONARR": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Queue": "3", "Missing": "27", "Series": "4", "Health issues": "1"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_SONARR": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestSonarrHint(t *testing.T) {
	tl, _ := load(t, "template: sonarr\nparams:\n  url: http://s.home.example:8989\n  api_key: \"${EZDASH_SECRET_SONARR}\"\n",
		map[string]string{"EZDASH_SECRET_SONARR": "k"})
	if !strings.Contains(tl.Hints["auth"], "API Key") || !strings.Contains(tl.Hints["not_found"], "URL Base") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestRadarr(t *testing.T) {
	hdr := map[string]string{"X-Api-Key": goodToken}
	srv := fake(t, map[string]fakeRoute{
		"/api/v3/queue":          {File: "radarr/queue.json", WantHeader: hdr, WantQuery: "page=1&pageSize=1"},
		"/api/v3/wanted/missing": {File: "radarr/missing.json", WantHeader: hdr, WantQuery: "page=1&pageSize=1"},
		"/api/v3/movie":          {File: "radarr/movie.json", WantHeader: hdr},
		"/api/v3/health":         {File: "radarr/health.json", WantHeader: hdr},
	})
	tile := "template: radarr\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_RADARR}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_RADARR": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Queue": "2", "Missing": "9", "Movies": "3", "Health issues": "0"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_RADARR": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestRadarrHint(t *testing.T) {
	tl, _ := load(t, "template: radarr\nparams:\n  url: http://r.home.example:7878\n  api_key: \"${EZDASH_SECRET_RADARR}\"\n",
		map[string]string{"EZDASH_SECRET_RADARR": "k"})
	if !strings.Contains(tl.Hints["auth"], "API Key") || !strings.Contains(tl.Hints["not_found"], "URL Base") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestPaperless(t *testing.T) {
	want := "Token " + goodToken
	files := map[string]string{
		"/api/documents/?page_size=1":                  "paperless/documents.json",
		"/api/documents/?is_in_inbox=true&page_size=1": "paperless/inbox.json",
		"/api/tags/?page_size=1":                       "paperless/tags.json",
		"/api/correspondents/?page_size=1":             "paperless/correspondents.json",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != want {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		f, ok := files[r.URL.RequestURI()]
		if !ok && r.URL.Path == "/api/documents/" && strings.Contains(r.URL.RawQuery, "is_in_inbox=") {
			// Upstream ignores any value but true/false and returns all documents.
			f, ok = "paperless/documents.json", true
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(filepath.Join("testdata", f))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	tile := "template: paperless\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_PL}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_PL": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Documents": "1284", "Inbox": "6", "Tags": "23", "Correspondents": "41"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_PL": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestPaperlessHint(t *testing.T) {
	tl, _ := load(t, "template: paperless\nparams:\n  url: http://p.home.example:8000\n  token: \"${EZDASH_SECRET_PL}\"\n",
		map[string]string{"EZDASH_SECRET_PL": "k"})
	if !strings.Contains(tl.Hints["auth"], "API Auth Token") || !strings.Contains(tl.Hints["not_found"], "sub path") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestImmichForbiddenHint(t *testing.T) {
	tl, _ := load(t, "template: immich\nparams:\n  url: http://im.home.example:2283\n  api_key: \"${EZDASH_SECRET_IM}\"\n",
		map[string]string{"EZDASH_SECRET_IM": "k"})
	if !strings.Contains(tl.Hints["forbidden"], "administrator") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

// TestHealthIssuesThreshold pins the off-by-one: thresholds are strict (value
// > warn), so one health issue must warn with warn: 0.
func TestHealthIssuesThreshold(t *testing.T) {
	for _, name := range []string{"sonarr", "radarr"} {
		tl, _ := load(t, "template: "+name+"\nparams:\n  url: http://x.home.example\n  api_key: \"${EZDASH_SECRET_K}\"\n",
			map[string]string{"EZDASH_SECRET_K": "k"})
		var found bool
		for _, b := range tl.Values {
			if b.Label == "Health issues" {
				found = true
				if b.Warn == nil || *b.Warn != 0 {
					t.Errorf("%s: Health issues warn = %v, want 0 (1 issue must warn)", name, b.Warn)
				}
			}
		}
		if !found {
			t.Errorf("%s: no Health issues value", name)
		}
	}
}
