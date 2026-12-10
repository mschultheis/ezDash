package templatetest

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func basic(user, pass string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
}

func TestTrueNAS(t *testing.T) {
	hdr := map[string]string{"Authorization": "Bearer " + goodToken}
	srv := fake(t, map[string]fakeRoute{
		"/api/v2.0/system/info": {File: "truenas/system_info.json", WantHeader: hdr},
		"/api/v2.0/pool":        {File: "truenas/pool.json", WantHeader: hdr},
		"/api/v2.0/alert/list":  {File: "truenas/alerts.json", WantHeader: hdr},
	})
	tile := "template: truenas\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_TN}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_TN": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Version": "TrueNAS-25.04.2.1", "Uptime": "273911.5",
		"Pools": "2", "Pools unhealthy": "1", "Alerts": "2"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_TN": badToken})
	allUnauthorized(t, values(t, tl, srcs), 5, badToken, goodToken)
}

func TestTrueNASHint(t *testing.T) {
	tl, _ := load(t, "template: truenas\nparams:\n  url: https://nas.home.example\n  api_key: \"${EZDASH_SECRET_TN}\"\n",
		map[string]string{"EZDASH_SECRET_TN": "k"})
	if !strings.Contains(tl.Hints["auth"], "plain http") || !strings.Contains(tl.Hints["not_found"], "removed in 27") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestMikroTikRouterOS(t *testing.T) {
	hdr := map[string]string{"Authorization": basic("monitor", goodToken)}
	srv := fake(t, map[string]fakeRoute{
		"/rest/system/resource": {File: "mikrotik-routeros/resource.json", WantHeader: hdr},
		"/rest/interface":       {File: "mikrotik-routeros/interface.json", WantHeader: hdr},
	})
	tile := "template: mikrotik-routeros\nparams:\n  url: " + srv.URL + "\n  user: monitor\n  password: \"${EZDASH_SECRET_ROS}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_ROS": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Version": "7.19.1 (stable)", "CPU": "3",
		"Free RAM": "805306368", "Uptime": "2w3d4h5m6s", "Interfaces up": "3"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_ROS": badToken})
	allUnauthorized(t, values(t, tl, srcs), 5, badToken, goodToken)
}

func TestMikroTikRouterOSHint(t *testing.T) {
	tl, _ := load(t, "template: mikrotik-routeros\nparams:\n  url: https://r.home.example\n  user: u\n  password: \"${EZDASH_SECRET_ROS}\"\n",
		map[string]string{"EZDASH_SECRET_ROS": "p"})
	if !strings.Contains(tl.Hints["forbidden"], "rest-api") || !strings.Contains(tl.Hints["tls"], "www-ssl") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestVaultwarden(t *testing.T) {
	srv := fake(t, map[string]fakeRoute{
		"/api/version": {File: "vaultwarden/version.json"},
		"/alive":       {File: "vaultwarden/alive.json"},
	})
	tl, srcs := load(t, "template: vaultwarden\nparams:\n  url: "+srv.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"Version": "1.34.3", "Server time": "2026-12-10T09:15:00.123456Z"})
	testutil.Eq(t, tl.Check, &config.Check{HTTP: srv.URL + "/alive"})
	testutil.Eq(t, tl.Href, srv.URL)
}

func TestOpenDTU(t *testing.T) {
	srv := fake(t, map[string]fakeRoute{
		"/api/livedata/status": {File: "opendtu/livedata.json", WantHeader: map[string]string{"Authorization": basic("admin", goodToken)}},
	})
	want := map[string]string{"Power": "523.4", "Yield today": "2874", "Yield total": "1893.512",
		"Inverters reachable": "2", "Inverters unreachable": "1"}
	tile := "template: opendtu\nparams:\n  url: " + srv.URL + "\n  password: \"${EZDASH_SECRET_DTU}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_DTU": goodToken})
	eqMap(t, values(t, tl, srcs), want)

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_DTU": badToken})
	allUnauthorized(t, values(t, tl, srcs), 5, badToken, goodToken)

	// Read-only access allowed: without a password param ezDash still sends
	// basic auth for user admin with an empty password; an OpenDTU that allows
	// read-only access ignores it, and the fake (no WantHeader) accepts any.
	open := fake(t, map[string]fakeRoute{"/api/livedata/status": {File: "opendtu/livedata.json"}})
	tl, srcs = load(t, "template: opendtu\nparams:\n  url: "+open.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), want)
}

func TestOpenDTUHint(t *testing.T) {
	tl, _ := load(t, "template: opendtu\nparams:\n  url: http://dtu.home.example\n", nil)
	if !strings.Contains(tl.Hints["auth"], "Allow readonly") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestIDRAC(t *testing.T) {
	hdr := map[string]string{"Authorization": basic("monitor", goodToken)}
	srv := fake(t, map[string]fakeRoute{
		"/redfish/v1/Systems/System.Embedded.1":         {File: "idrac/system.json", WantHeader: hdr},
		"/redfish/v1/Chassis/System.Embedded.1/Thermal": {File: "idrac/thermal.json", WantHeader: hdr},
		"/redfish/v1/Chassis/System.Embedded.1/Power":   {File: "idrac/power.json", WantHeader: hdr},
	})
	tile := "template: idrac\nparams:\n  url: " + srv.URL + "\n  user: monitor\n  password: \"${EZDASH_SECRET_IDRAC}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_IDRAC": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Power state": "On", "Health": "Warning", "Inlet": "23", "Power draw": "186"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_IDRAC": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestIDRACHint(t *testing.T) {
	tl, _ := load(t, "template: idrac\nparams:\n  url: https://idrac.home.example\n  user: u\n  password: \"${EZDASH_SECRET_IDRAC}\"\n",
		map[string]string{"EZDASH_SECRET_IDRAC": "p"})
	if !strings.Contains(tl.Hints["not_found"], "System.Embedded.1") || !strings.Contains(tl.Hints["tls"], "insecure_tls") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestInfluxDBHealth(t *testing.T) {
	srv := fake(t, map[string]fakeRoute{"/health": {File: "influxdb-health/health.json"}})
	tl, srcs := load(t, "template: influxdb-health\nparams:\n  url: "+srv.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"Status": "pass", "Version": "v2.7.11", "Message": "ready for queries and writes"})
	testutil.Eq(t, tl.Check, &config.Check{HTTP: srv.URL + "/health"})

	// A failing server answers 503 with the body; the tile shows the class.
	bad := fake(t, map[string]fakeRoute{"/health": {File: "influxdb-health/health_fail.json", Status: http.StatusServiceUnavailable}})
	tl, srcs = load(t, "template: influxdb-health\nparams:\n  url: "+bad.URL+"\n", nil)
	for l, v := range values(t, tl, srcs) {
		if v != "error: HTTP 503" {
			t.Errorf("%s = %q", l, v)
		}
	}
}

func TestInfluxDBHealthHint(t *testing.T) {
	tl, _ := load(t, "template: influxdb-health\nparams:\n  url: http://i.home.example:8086\n", nil)
	if !strings.Contains(tl.Hints["not_found"], "/ping") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

// TestLinkIntegrations: no values, a link tile whose default check is the
// service's own endpoint.
func TestLinkIntegrations(t *testing.T) {
	for _, tc := range []struct{ name, check string }{
		{"zigbee2mqtt", ""},
		{"dozzle", "/healthcheck"},
		{"cockpit", "/ping"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tl, srcs := load(t, "template: "+tc.name+"\nparams:\n  url: http://svc.home.example:8080\n", nil)
			testutil.Eq(t, tl.Widget, "link")
			testutil.Eq(t, len(tl.Values), 0)
			testutil.Eq(t, len(srcs), 0)
			testutil.Eq(t, tl.Href, "http://svc.home.example:8080")
			testutil.Eq(t, tl.Check, &config.Check{HTTP: "http://svc.home.example:8080" + tc.check})
		})
	}
}

// discoveredTile merges one discovered tile of template tpl (url pointing at
// the fake service) into a small dashboard and returns it.
func discoveredTile(t *testing.T, tpl, url, healthRef string) config.Tile {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"ezdash.yaml":    "title: Test\n",
		"sources.yaml":   "sources: {}\n",
		"dashboard.yaml": "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n          - { id: x, title: X, widget: link, href: \"https://x.home.example\" }\n",
	} {
		testutil.Require(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600) == nil)
	}
	r := secrets.FromEnv()
	base, err := config.LoadWith(dir, r)
	testutil.Require(t, err == nil, err)
	d := config.DiscoveredTile{Ref: config.ObjectRef{Provider: config.ProviderDocker, Kind: "container", Name: tpl},
		ID: "docker." + tpl, Title: tpl, Template: tpl, Params: map[string]string{"url": url}, HealthRef: healthRef}
	c, st := config.MergeDiscovered(base, dir, r, []config.DiscoveredTile{d})
	testutil.Eq(t, st[0].State, config.DiscoveredStateTile)
	for _, p := range c.Pages {
		for _, g := range p.Groups {
			for _, tl := range g.Tiles {
				if tl.ID == d.ID {
					return tl
				}
			}
		}
	}
	t.Fatal("discovered tile missing")
	return config.Tile{}
}

// staticHealth is a discovery.HealthProvider with a fixed answer.
type staticHealth map[string]discovery.HealthStatus

func (s staticHealth) Health(context.Context) (map[string]discovery.HealthStatus, error) {
	return s, nil
}

// polled returns a HealthCache that has completed its first poll of p.
func polled(t *testing.T, name string, p discovery.HealthProvider, now time.Time) *discovery.HealthCache {
	t.Helper()
	h := discovery.NewHealthCache(name, func() time.Time { return now })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go h.Run(ctx, p, time.Hour)
	deadline := time.Now().Add(5 * time.Second)
	for h.Err() != nil {
		if time.Now().After(deadline) {
			t.Fatal("health poll did not finish")
		}
		time.Sleep(time.Millisecond)
	}
	return h
}

// TestDiscoveredLinkTilesUseDockerHealth: the status of a discovered link
// tile comes from the container's healthcheck; the service itself is never
// asked (spec 6.6, platform health beats meta.check).
func TestDiscoveredLinkTilesUseDockerHealth(t *testing.T) {
	var hits atomic.Int64
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.Error(w, "must not be called", http.StatusTeapot)
	}))
	t.Cleanup(svc.Close)

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	cache := polled(t, "docker", staticHealth{
		"docker:dozzle":      discovery.ParseDockerStatus("running", "Up 5 minutes (healthy)"),
		"docker:zigbee2mqtt": discovery.ParseDockerStatus("running", "Up 5 seconds (health: starting)"),
		"docker:cockpit":     discovery.ParseDockerStatus("running", "Up 2 hours (unhealthy)"),
	}, now)
	h := check.Health{Docker: cache, Now: func() time.Time { return now }}

	for _, tc := range []struct {
		tpl, status, detail string
		up                  bool
	}{
		{"dozzle", check.StatusOK, "docker: healthy (since <1 min)", true},
		{"zigbee2mqtt", check.StatusWarn, "docker: starting (since <1 min)", true},
		{"cockpit", check.StatusError, "docker: unhealthy (since <1 min)", false},
	} {
		t.Run(tc.tpl, func(t *testing.T) {
			tl := discoveredTile(t, tc.tpl, svc.URL, "docker:"+tc.tpl)
			testutil.Eq(t, tl.Check, &config.Check{Docker: tc.tpl})
			r := h.Run(context.Background(), *tl.Check, time.Second)
			testutil.Eq(t, r.Status, tc.status)
			testutil.Eq(t, r.Detail, tc.detail)
			testutil.Eq(t, r.Up, tc.up)
		})
	}
	testutil.Eq(t, hits.Load(), int64(0))

	// Without platform health the template's own HTTP check applies.
	tl := discoveredTile(t, "dozzle", svc.URL, "")
	testutil.Eq(t, tl.Check, &config.Check{HTTP: svc.URL + "/healthcheck"})
}
