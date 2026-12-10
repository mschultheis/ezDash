package templatetest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// promFake answers /api/v1/query with one sample (42) and records the PromQL
// of every request.
func promFake(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/query" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		queries = append(queries, r.FormValue("query"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1700000000,"42"]}]}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), queries...)
	}
}

func wantQueries(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("queries = %q, want %d", got, len(want))
	}
	for _, w := range want {
		found := false
		for _, g := range got {
			if g == w {
				found = true
			}
		}
		if !found {
			t.Errorf("query %q not sent; got %q", w, got)
		}
	}
}

func TestLonghorn(t *testing.T) {
	srv := fake(t, map[string]fakeRoute{
		"/v1/volumes": {File: "longhorn/volumes.json"},
		"/v1/nodes":   {File: "longhorn/nodes.json"},
	})
	tl, srcs := load(t, "template: longhorn\nparams:\n  url: "+srv.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"Volumes": "4", "Degraded": "1", "Capacity": "3500", "Available": "2000"})
	if tl.Widget != "list" || tl.Values[2].Unit != "bbytes" {
		t.Errorf("widget=%s unit=%s", tl.Widget, tl.Values[2].Unit)
	}
}

func TestTechnitium(t *testing.T) {
	srv := fake(t, map[string]fakeRoute{
		"/api/dashboard/stats/get": {File: "technitium/stats.json", WantQuery: "type=LastHour", WantHeader: map[string]string{"Authorization": "Bearer " + goodToken}},
	})
	tile := "template: technitium\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_DNS}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_DNS": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Queries": "925", "Blocked": "49", "Clients": "6"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_DNS": badToken})
	allUnauthorized(t, values(t, tl, srcs), 3, badToken, goodToken)
}

func TestTechnitiumTokenNeverShown(t *testing.T) {
	const tok = "tok/with+special&chars=1"
	srv := fake(t, map[string]fakeRoute{
		"/api/dashboard/stats/get": {Status: 500, File: "technitium/stats.json"},
	})
	tile := "template: technitium\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_DNS}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_DNS": tok})
	check := func(got map[string]string, prefix string) {
		t.Helper()
		if len(got) != 3 {
			t.Fatalf("values = %v", got)
		}
		for l, v := range got {
			if !strings.HasPrefix(v, prefix) {
				t.Errorf("%s = %q, want prefix %q", l, v, prefix)
			}
			for _, s := range []string{tok, url.QueryEscape(tok), url.PathEscape(tok)} {
				if strings.Contains(v, s) {
					t.Errorf("%s leaks the token: %q", l, v)
				}
			}
		}
	}
	got := values(t, tl, srcs)
	for _, v := range got {
		if v != "error: HTTP 500" {
			t.Errorf("value = %q, want error: HTTP 500", v)
		}
	}
	check(got, "error: HTTP 500")

	// Closed server: transport errors. A fresh load avoids the short-lived
	// shared result cache of the first sources.
	srv.Close()
	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_DNS": tok})
	got = values(t, tl, srcs)
	check(got, "error: connection refused")
}

func TestTailscale(t *testing.T) {
	hdr := map[string]string{"Authorization": "Bearer " + goodToken}
	srv := fake(t, map[string]fakeRoute{
		"/api/v2/tailnet/-/devices":           {File: "tailscale/devices.json", WantHeader: hdr},
		"/api/v2/tailnet/example.com/devices": {File: "tailscale/devices.json", WantHeader: hdr},
	})
	env := map[string]string{"EZDASH_SECRET_TS": goodToken}
	want := map[string]string{"Devices": "3", "Online": "2", "Updates": "2"}
	tile := "template: tailscale\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_TS}\"\n"
	tl, srcs := load(t, tile, env)
	eqMap(t, values(t, tl, srcs), want)

	tl, srcs = load(t, tile+"  tailnet: example.com\n", env)
	eqMap(t, values(t, tl, srcs), want)

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_TS": badToken})
	allUnauthorized(t, values(t, tl, srcs), 3, badToken, goodToken)
}

func TestNfSensei(t *testing.T) {
	hdr := map[string]string{"X-API-Key": goodToken}
	srv := fake(t, map[string]fakeRoute{
		"/api/v1/system/info":  {File: "nfsensei/info.json", WantHeader: hdr},
		"/api/v1/system/stats": {File: "nfsensei/stats.json", WantHeader: hdr},
		"/api/v1/gateways":     {File: "nfsensei/gateways.json", WantHeader: hdr},
	})
	env := map[string]string{"EZDASH_SECRET_NF": goodToken}
	tile := "template: nfsensei\nparams:\n  url: " + srv.URL + "\n  key: \"${EZDASH_SECRET_NF}\"\n"
	tl, srcs := load(t, tile, env)
	eqMap(t, values(t, tl, srcs), map[string]string{"Version": "1.4.2", "CPU": "12.5", "RAM": "41", "Gateway": "online"})

	// Field names are overridable.
	tl, srcs = load(t, tile+"  ram_query: \"/api/v1/system/stats $.cpu_percent\"\n", env)
	eqMap(t, values(t, tl, srcs), map[string]string{"Version": "1.4.2", "CPU": "12.5", "RAM": "12.5", "Gateway": "online"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_NF": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestNfSenseiProbes(t *testing.T) {
	srv, got := promFake(t)
	tl, srcs := load(t, "template: nfsensei-probes\nparams:\n  url: "+srv.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"Ping 1h": "42", "RTT": "42", "DNS 1h": "42", "DNS answer": "42"})
	wantQueries(t, got(),
		`100 * avg_over_time(max(probe_success{device="nfsensei",job="blackbox-icmp"})[1h:1m])`,
		`1000 * max(probe_icmp_duration_seconds{device="nfsensei",phase="rtt"})`,
		`100 * avg_over_time(max(probe_success{device="nfsensei",job="blackbox-dns"})[1h:1m])`,
		`1000 * max(probe_duration_seconds{device="nfsensei",job="blackbox-dns"})`)
}

func TestNfSenseiProbesDevice(t *testing.T) {
	srv, got := promFake(t)
	tl, srcs := load(t, "template: nfsensei-probes\nparams:\n  url: "+srv.URL+"\n  device: pi-dns\n", nil)
	values(t, tl, srcs)
	for _, q := range got() {
		if !strings.Contains(q, `device="pi-dns"`) {
			t.Errorf("query %q lacks device", q)
		}
	}
}

func TestMikroTik(t *testing.T) {
	srv, got := promFake(t)
	tl, srcs := load(t, "template: mikrotik-mktxp\nparams:\n  url: "+srv.URL+"\n  router: sw1\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"Ports up": "42", "Traffic": "42", "CPU": "42", "Temp": "42"})
	wantQueries(t, got(),
		`count(mktxp_interface_running{routerboard_name="sw1",name=~"ether.*|sfp.*"} == 1)`,
		`sum(rate(mktxp_interface_rx_byte_total{routerboard_name="sw1",name=~"ether.*|sfp.*"}[5m]))`,
		`max(mktxp_system_cpu_load{routerboard_name="sw1"})`,
		`max(mktxp_system_cpu_temperature{routerboard_name="sw1"}) or max(mktxp_system_board_temperature1{routerboard_name="sw1"})`)
	if tl.Title != "sw1" {
		t.Errorf("title = %q", tl.Title)
	}
}

func TestFritzBox(t *testing.T) {
	srv, got := promFake(t)
	tl, srcs := load(t, "template: fritzbox-exporter\nparams:\n  url: "+srv.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"Uptime": "42", "WAN in": "42", "WAN out": "42", "DSL sync": "42"})
	wantQueries(t, got(),
		`max({__name__=~"fritz_uptime(_total|_seconds)?"})`,
		`sum({__name__=~"fritz_wan_datarate(_bytes)?",direction="rx"})`,
		`sum({__name__=~"fritz_wan_datarate(_bytes)?",direction="tx"})`,
		`1000 * max(fritz_dsl_datarate{direction="rx",type="curr"})`)
}
