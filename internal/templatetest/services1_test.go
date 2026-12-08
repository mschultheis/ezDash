package templatetest

import (
	"reflect"
	"strings"
	"testing"
)

const goodToken = "tok-0123456789-abcdef-GOOD"
const badToken = "tok-0123456789-abcdef-BAD!"

func eqMap(t *testing.T, got, want map[string]string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("values = %v, want %v", got, want)
	}
}

// allUnauthorized checks every value is "error: HTTP 401" and no error text
// contains a secret.
func allUnauthorized(t *testing.T, got map[string]string, n int, secrets ...string) {
	t.Helper()
	if len(got) != n {
		t.Fatalf("values = %v, want %d entries", got, n)
	}
	for l, v := range got {
		if v != "error: HTTP 401" {
			t.Errorf("%s = %q, want error: HTTP 401", l, v)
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
		"/api/v1/applications": {File: "argocd/applications.json", WantHeader: map[string]string{"Authorization": "Bearer " + goodToken}},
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

	// Three entities with labels; a non-numeric state yields its text.
	tl, srcs = load(t, base+"  entity_1: sensor.temp\n  label_1: Temp\n  unit_1: \"°C\"\n"+
		"  entity_2: light.kitchen\n  label_2: Kitchen\n  entity_3: sensor.pressure\n", env)
	eqMap(t, values(t, tl, srcs), map[string]string{"Temp": "21.5", "Kitchen": "on", "sensor.pressure": "1013"})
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
