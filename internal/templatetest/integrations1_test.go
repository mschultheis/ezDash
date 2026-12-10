package templatetest

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const (
	pveID     = "monitor@pve!ezdash"
	pveSecret = "pve-test-secret"
)

// pveFake serves /api2/json/cluster/resources by its type query.
func pveFake(t *testing.T, auth string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api2/json/cluster/resources" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != auth {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		file := map[string]string{"node": "nodes.json", "vm": "vms.json"}[r.URL.Query().Get("type")]
		data, err := os.ReadFile(filepath.Join("testdata", "proxmox", file))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// noAuthHeader serves file at path and answers 400 when the request carries an
// Authorization header (even an empty one).
func noAuthHeader(t *testing.T, path, file string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Header["Authorization"]; ok {
			http.Error(w, "unexpected Authorization header", http.StatusBadRequest)
			return
		}
		if r.URL.Path != path {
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
	t.Cleanup(srv.Close)
	return srv
}

func TestProxmox(t *testing.T) {
	srv := pveFake(t, "PVEAPIToken="+pveID+"="+pveSecret)
	tile := "template: proxmox\nparams:\n  url: " + srv.URL + "\n  token_id: \"" + pveID + "\"\n  token_secret: \"${EZDASH_SECRET_PVE}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_PVE": pveSecret})
	eqMap(t, values(t, tl, srcs), map[string]string{
		"Nodes online": "2", "Running": "2", "CPU load": "0.21", "RAM used": "12884901888"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_PVE": "wrong-secret-value"})
	got := values(t, tl, srcs)
	for l, v := range got {
		if v != "error: HTTP 401: token rejected" || strings.Contains(v, pveSecret) {
			t.Errorf("%s = %q", l, v)
		}
	}
}

func TestProxmoxHint(t *testing.T) {
	tl, _ := load(t, "template: proxmox\nparams:\n  url: https://pve.home.example:8006\n  token_id: a@pve!b\n  token_secret: \"${EZDASH_SECRET_PVE}\"\n",
		map[string]string{"EZDASH_SECRET_PVE": pveSecret})
	if !strings.Contains(tl.Hints["forbidden"], "PVEAuditor") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestTraefik(t *testing.T) {
	const basic = "Basic dGVzdDp0ZXN0"
	srv := noAuthHeader(t, "/api/overview", "traefik/overview.json")
	tl, srcs := load(t, "template: traefik\nparams:\n  url: "+srv.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"Routers": "24", "Router errors": "2", "Services": "30", "Service errors": "1"})

	srv = fake(t, map[string]fakeRoute{"/api/overview": {File: "traefik/overview.json", WantHeader: map[string]string{"Authorization": basic}}})
	tile := "template: traefik\nparams:\n  url: " + srv.URL + "\n  authorization: \"${EZDASH_SECRET_TR}\"\n"
	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_TR": basic})
	eqMap(t, values(t, tl, srcs), map[string]string{"Routers": "24", "Router errors": "2", "Services": "30", "Service errors": "1"})
	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_TR": "Basic Ym9ndXM6Ym9ndXM="})
	allUnauthorized(t, values(t, tl, srcs), 4, basic)
}

func TestTraefikHint(t *testing.T) {
	tl, _ := load(t, "template: traefik\nparams:\n  url: http://traefik.home.example:8080\n", nil)
	if !strings.Contains(tl.Hints["not_found"], "api.insecure") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestOPNsense(t *testing.T) {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(goodToken+":"+"sec-"+goodToken))
	hdr := map[string]string{"Authorization": want}
	srv := fake(t, map[string]fakeRoute{
		"/api/routes/gateway/status":               {File: "opnsense/gateways.json", WantHeader: hdr},
		"/api/diagnostics/firewall/pf_states":      {File: "opnsense/states.json", WantHeader: hdr},
		"/api/diagnostics/system/system_resources": {File: "opnsense/resources.json", WantHeader: hdr},
		"/api/diagnostics/traffic/interface":       {File: "opnsense/traffic.json", WantHeader: hdr},
	})
	tile := "template: opnsense\nparams:\n  url: " + srv.URL + "\n  key: \"${EZDASH_SECRET_K}\"\n  secret: \"${EZDASH_SECRET_S}\"\n"
	env := map[string]string{"EZDASH_SECRET_K": goodToken, "EZDASH_SECRET_S": "sec-" + goodToken}
	tl, srcs := load(t, tile, env)
	eqMap(t, values(t, tl, srcs), map[string]string{
		"Gateway": "Online", "States": "1523", "RAM used": "2147483648", "WAN in total": "123456789012"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_K": badToken, "EZDASH_SECRET_S": "x"})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestOPNsenseHint(t *testing.T) {
	tl, _ := load(t, "template: opnsense\nparams:\n  url: https://fw.home.example\n  key: \"${EZDASH_SECRET_K}\"\n  secret: \"${EZDASH_SECRET_S}\"\n",
		map[string]string{"EZDASH_SECRET_K": "k", "EZDASH_SECRET_S": "s"})
	if !strings.Contains(tl.Hints["forbidden"], "privileges") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

// dsmFake emulates the DSM web API: login on entry.cgi, then data calls that
// need the _sid query parameter. It counts logins and logouts.
type dsmFake struct {
	srv             *httptest.Server
	mu              sync.Mutex
	logins, logouts int
	logoutSID       string
}

func newDSM(t *testing.T) *dsmFake {
	t.Helper()
	d := &dsmFake{}
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", "synology", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	d.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/webapi/entry.cgi" {
			http.NotFound(w, r)
			return
		}
		var body []byte
		switch q.Get("api") + "/" + q.Get("method") {
		case "SYNO.API.Auth/login":
			if q.Get("account") != "monitor" || q.Get("passwd") != "pw&=1" || q.Get("format") != "sid" || q.Get("version") != "6" {
				_, _ = w.Write([]byte(`{"error":{"code":400},"success":false}`))
				return
			}
			d.mu.Lock()
			d.logins++
			d.mu.Unlock()
			body = read("login.json")
		case "SYNO.API.Auth/logout":
			d.mu.Lock()
			d.logouts++
			d.logoutSID = q.Get("_sid")
			d.mu.Unlock()
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		default:
			if q.Get("_sid") != "SID-0123456789-GOOD" {
				_, _ = w.Write([]byte(`{"error":{"code":119},"success":false}`))
				return
			}
			switch {
			case q.Get("api") == "SYNO.Core.System" && q.Get("type") == "storage":
				body = read("storage.json")
			case q.Get("api") == "SYNO.Core.System":
				body = read("info.json")
			case q.Get("api") == "SYNO.Core.System.Utilization":
				body = read("util.json")
			default:
				http.NotFound(w, r)
				return
			}
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(d.srv.Close)
	return d
}

func TestSynology(t *testing.T) {
	d := newDSM(t)
	tile := "template: synology\nparams:\n  url: " + d.srv.URL + "\n  user: monitor\n  password: \"${EZDASH_SECRET_DSM}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_DSM": "pw&=1"})
	eqMap(t, values(t, tl, srcs), map[string]string{"Volume": "normal", "Used": "3996160000000", "Temp": "41", "RAM": "38"})
	d.mu.Lock()
	logins := d.logins
	d.mu.Unlock()
	if logins != 1 {
		t.Errorf("logins = %d, want 1 (session reused)", logins)
	}
	for _, s := range srcs {
		if c, ok := s.(io.Closer); ok {
			_ = c.Close()
		}
	}
	d.mu.Lock()
	logouts, sid := d.logouts, d.logoutSID
	d.mu.Unlock()
	if logouts != 1 || sid != "SID-0123456789-GOOD" {
		t.Errorf("logouts = %d with _sid %q, want 1 with the session id", logouts, sid)
	}

	tl, srcs = load(t, tile+"  volume: volume_2\n", map[string]string{"EZDASH_SECRET_DSM": "pw&=1"})
	got := values(t, tl, srcs)
	if got["Volume"] != "degraded" || got["Used"] != "100000000000" {
		t.Errorf("volume_2 = %v", got)
	}
}

func TestSynologyLoginFailure(t *testing.T) {
	d := newDSM(t)
	tile := "template: synology\nparams:\n  url: " + d.srv.URL + "\n  user: monitor\n  password: \"${EZDASH_SECRET_DSM}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_DSM": "wrongpw"})
	for l, v := range values(t, tl, srcs) {
		if !strings.HasPrefix(v, "error: login ") || strings.Contains(v, "wrongpw") {
			t.Errorf("%s = %q", l, v)
		}
	}
	if !strings.Contains(tl.Hints["login"], "2-step") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestKubernetesClusterPrometheus(t *testing.T) {
	srv, got := promFake(t)
	tl, srcs := load(t, "template: kubernetes-cluster-prometheus\nparams:\n  url: "+srv.URL+"\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"Nodes ready": "42", "Pods running": "42", "Pods failed": "42", "CPU": "42", "RAM": "42"})
	wantQueries(t, got(),
		`sum(kube_node_status_condition{condition="Ready",status="true"})`,
		`sum(kube_pod_status_phase{phase="Running"})`,
		`sum(kube_pod_status_phase{phase=~"Failed|Unknown"}) or vector(0)`,
		`100 * (1 - avg(rate(node_cpu_seconds_total{mode="idle"}[5m])))`,
		`100 * (1 - sum(node_memory_MemAvailable_bytes) / sum(node_memory_MemTotal_bytes))`)
	if tl.Widget != "list" {
		t.Errorf("widget = %s", tl.Widget)
	}
}

func TestKubernetesClusterPrometheusNoToken(t *testing.T) {
	srv := noAuthHeader(t, "/api/v1/query", "k8s/query.json")
	tl, srcs := load(t, "template: kubernetes-cluster-prometheus\nparams:\n  url: "+srv.URL+"\n", nil)
	for l, v := range values(t, tl, srcs) {
		if v != "3" {
			t.Errorf("%s = %q", l, v)
		}
	}
}

func TestKubernetesClusterPrometheusToken(t *testing.T) {
	var mu sync.Mutex
	var auth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auth = append(auth, r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1700000000,"3"]}]}}`))
	}))
	t.Cleanup(srv.Close)
	tl, srcs := load(t, "template: kubernetes-cluster-prometheus\nparams:\n  url: "+srv.URL+"\n  token: \"${EZDASH_SECRET_PROM}\"\n",
		map[string]string{"EZDASH_SECRET_PROM": goodToken})
	values(t, tl, srcs)
	mu.Lock()
	defer mu.Unlock()
	for _, a := range auth {
		if a != "Bearer "+goodToken { // exact header with the param set
			t.Errorf("Authorization = %q", a)
		}
	}
	if len(auth) == 0 {
		t.Fatal("no request")
	}
}

func TestKubernetesClusterPrometheusHint(t *testing.T) {
	tl, _ := load(t, "template: kubernetes-cluster-prometheus\nparams:\n  url: http://prom.home.example:9090\n", nil)
	if !strings.Contains(tl.Hints["no_value"], "kube-state-metrics") {
		t.Errorf("hints = %v", tl.Hints)
	}
}
