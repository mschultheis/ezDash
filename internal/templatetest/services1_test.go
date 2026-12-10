package templatetest

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
)

func writeCfg(t *testing.T, dir, tile string) {
	t.Helper()
	files := map[string]string{
		"sources.yaml":   "sources: {}\n",
		"dashboard.yaml": "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n          - " + strings.ReplaceAll(strings.TrimRight(tile, "\n"), "\n", "\n            ") + "\n",
	}
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

const goodToken = "tok-0123456789-abcdef-GOOD"
const badToken = "tok-0123456789-abcdef-BAD!"

func eqMap(t *testing.T, got, want map[string]string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("values = %v, want %v", got, want)
	}
}

// allUnauthorized checks every value is "error: HTTP 401: token rejected" and no error text
// contains a secret.
func allUnauthorized(t *testing.T, got map[string]string, n int, secrets ...string) {
	t.Helper()
	if len(got) != n {
		t.Fatalf("values = %v, want %d entries", got, n)
	}
	for l, v := range got {
		if v != "error: HTTP 401: token rejected" {
			t.Errorf("%s = %q, want error: HTTP 401: token rejected", l, v)
		}
		for _, s := range secrets {
			if strings.Contains(v, s) {
				t.Errorf("%s leaks a secret: %q", l, v)
			}
		}
	}
}

func TestArgoCD(t *testing.T) {
	srv := fake(t, map[string]fakeRoute{
		"/api/v1/applications": {File: "argocd/applications.json", WantQuery: "fields=items.status.sync.status,items.status.health.status", WantHeader: map[string]string{"Authorization": "Bearer " + goodToken}},
	})
	tile := "template: argocd\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_ARGO}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_ARGO": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Apps": "5", "Synced": "4", "OutOfSync": "1", "Degraded": "1"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_ARGO": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestGrafanaAlerts(t *testing.T) {
	srv := fake(t, map[string]fakeRoute{
		"/api/prometheus/grafana/api/v1/alerts": {File: "grafana/alerts.json", WantHeader: map[string]string{"Authorization": "Bearer " + goodToken}},
	})
	tile := "template: grafana-alerts\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_GF}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_GF": goodToken})
	// "Alerting (Error)" and "Normal (NoData)" carry a reason suffix and are not counted.
	eqMap(t, values(t, tl, srcs), map[string]string{"Firing": "2", "Pending": "1"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_GF": badToken})
	allUnauthorized(t, values(t, tl, srcs), 2, badToken, goodToken)
}

func TestHomeAssistant(t *testing.T) {
	hdr := map[string]string{"Authorization": "Bearer " + goodToken}
	srv := fake(t, map[string]fakeRoute{
		"/api/states/sensor.temp":     {File: "homeassistant/temp.json", WantHeader: hdr},
		"/api/states/light.kitchen":   {File: "homeassistant/light.json", WantHeader: hdr},
		"/api/states/sensor.pressure": {File: "homeassistant/pressure.json", WantHeader: hdr},
	})
	env := map[string]string{"EZDASH_SECRET_HA": goodToken}
	base := "template: home-assistant\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_HA}\"\n"

	// Only entity_1: exactly one value, label defaults to the entity id.
	tl, srcs := load(t, base+"  entity_1: sensor.temp\n", env)
	eqMap(t, values(t, tl, srcs), map[string]string{"sensor.temp": "21.5"})

	// All three entities with labels; a non-numeric state yields its text.
	tl, srcs = load(t, base+"  entity_1: sensor.temp\n  label_1: Temp\n  unit_1: \"°C\"\n"+
		"  entity_2: light.kitchen\n  label_2: Kitchen\n  entity_3: sensor.pressure\n  label_3: Pressure\n  unit_3: hPa\n", env)
	eqMap(t, values(t, tl, srcs), map[string]string{"Temp": "21.5", "Kitchen": "on", "Pressure": "1013"})
	if len(tl.Values) != 3 || tl.Values[2].Unit != "hPa" {
		t.Errorf("values = %+v", tl.Values)
	}
	if tl.Values[0].Unit != "°C" {
		t.Errorf("unit_1 = %q", tl.Values[0].Unit)
	}

	// Wrong token.
	tl, srcs = load(t, base+"  entity_1: sensor.temp\n  entity_2: light.kitchen\n", map[string]string{"EZDASH_SECRET_HA": badToken})
	allUnauthorized(t, values(t, tl, srcs), 2, badToken, goodToken)
}

func TestUniFi(t *testing.T) {
	srv := fake(t, map[string]fakeRoute{
		"/proxy/network/api/s/default/stat/health": {File: "unifi/health.json", WantHeader: map[string]string{"X-API-KEY": goodToken}},
		"/api/s/lab/stat/health":                   {File: "unifi/health.json", WantHeader: map[string]string{"X-API-KEY": goodToken}},
	})
	env := map[string]string{"EZDASH_SECRET_UNIFI": goodToken}
	want := map[string]string{"WAN": "ok", "LAN users": "14", "WLAN users": "22", "Devices": "6"}

	// UniFi OS console: the /proxy/network prefix goes into url, site defaults to "default".
	tile := "template: unifi\nparams:\n  url: " + srv.URL + "/proxy/network\n  key: \"${EZDASH_SECRET_UNIFI}\"\n"
	tl, srcs := load(t, tile, env)
	eqMap(t, values(t, tl, srcs), want)

	// Classic controller with a named site.
	tile = "template: unifi\nparams:\n  url: " + srv.URL + "\n  key: \"${EZDASH_SECRET_UNIFI}\"\n  site: lab\n"
	tl, srcs = load(t, tile, env)
	eqMap(t, values(t, tl, srcs), want)

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_UNIFI": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

// A fourth entity is not offered (a stat tile shows at most three values).
func TestHomeAssistantEntity4Rejected(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, "template: home-assistant\nparams:\n  url: http://ha:8123\n  token: \"${EZDASH_SECRET_HA}\"\n  entity_1: a.b\n  entity_4: c.d\n")
	t.Setenv("EZDASH_SECRET_HA", goodToken)
	_, err := config.LoadWith(dir, secrets.FromEnv())
	if err == nil || !strings.Contains(err.Error(), "unknown param") {
		t.Fatalf("err = %v, want unknown param", err)
	}
}

// A source that sends no credential header gets 401 from a server that wants
// one: every value is an HTTP 401 error and nothing leaks.
func TestMissingCredentialHeader(t *testing.T) {
	cases := []struct {
		tmpl, extra, secret, path string
		n                         int
	}{
		{"argocd", "", "ARGO", "/api/v1/applications", 4},
		{"grafana-alerts", "", "GF", "/api/prometheus/grafana/api/v1/alerts", 2},
		{"home-assistant", "  entity_1: sensor.temp\n", "HA", "/api/states/sensor.temp", 1},
		{"unifi", "", "UNIFI", "/api/s/default/stat/health", 4},
	}
	for _, c := range cases {
		t.Run(c.tmpl, func(t *testing.T) {
			// The route demands a header no template sends.
			srv := fake(t, map[string]fakeRoute{c.path: {File: "unifi/health.json", WantHeader: map[string]string{"X-Absent": "1"}}})
			key := "token"
			if c.tmpl == "unifi" {
				key = "key"
			}
			tile := "template: " + c.tmpl + "\nparams:\n  url: " + srv.URL + "\n  " + key + ": \"${EZDASH_SECRET_" + c.secret + "}\"\n" + c.extra
			tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_" + c.secret: goodToken})
			allUnauthorized(t, values(t, tl, srcs), c.n, goodToken)
		})
	}
}
