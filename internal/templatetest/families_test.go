package templatetest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/engine"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// Fixed range window of the range-query tests: three one-minute steps.
var (
	rangeStart = time.Unix(1700000000, 0)
	rangeEnd   = time.Unix(1700000180, 0)
)

const rangeStep = time.Minute

// recorder keeps the requests of a fake monitoring backend.
type recorder struct {
	mu    sync.Mutex
	paths []string
	qs    []string // query (PromQL / InfluxQL) per request
	auth  []string
	db    []string
}

func (r *recorder) add(path, q, auth, db string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.paths = append(r.paths, path)
	r.qs = append(r.qs, q)
	r.auth = append(r.auth, auth)
	r.db = append(r.db, db)
}

func (r *recorder) queries() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.qs)
}

func (r *recorder) last() (path, q, auth, db string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(r.qs) - 1
	return r.paths[n], r.qs[n], r.auth[n], r.db[n]
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "families", name))
	testutil.Require(t, err == nil, err)
	return data
}

// promBackend serves the instant and range fixtures of a Prometheus API.
func promBackend(t *testing.T) (*httptest.Server, *recorder) {
	t.Helper()
	return promBackendBy(t, nil)
}

// promBackendBy is promBackend; an instant query containing a key of by
// answers with that value instead of the fixture's 42.
func promBackendBy(t *testing.T, by map[string]float64) (*httptest.Server, *recorder) {
	t.Helper()
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var file string
		switch r.URL.Path {
		case "/api/v1/query":
			file = "prom_vector.json"
		case "/api/v1/query_range":
			file = "prom_matrix.json"
		default:
			http.NotFound(w, r)
			return
		}
		rec.add(r.URL.Path, r.FormValue("query"), r.Header.Get("Authorization"), "")
		w.Header().Set("Content-Type", "application/json")
		for k, v := range by {
			if strings.Contains(r.FormValue("query"), k) && r.URL.Path == "/api/v1/query" {
				_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1700000000,"` + strconv.FormatFloat(v, 'f', -1, 64) + `"]}]}}`))
				return
			}
		}
		_, _ = w.Write(fixture(t, file))
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

// influxBackend serves the InfluxDB fixture on /query.
func influxBackend(t *testing.T) (*httptest.Server, *recorder) {
	t.Helper()
	return influxBackendBy(t, nil)
}

// influxBackendBy is influxBackend; a query containing a key of by answers
// with that one value instead of the fixture's series.
func influxBackendBy(t *testing.T, by map[string]float64) (*httptest.Server, *recorder) {
	t.Helper()
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/query" {
			http.NotFound(w, r)
			return
		}
		rec.add(r.URL.Path, r.FormValue("q"), r.Header.Get("Authorization"), r.FormValue("db"))
		w.Header().Set("Content-Type", "application/json")
		for k, v := range by {
			if strings.Contains(r.FormValue("q"), k) {
				_, _ = w.Write([]byte(`{"results":[{"series":[{"columns":["time","v"],"values":[[1700000000,` + strconv.FormatFloat(v, 'f', -1, 64) + `]]}]}]}`))
				return
			}
		}
		_, _ = w.Write(fixture(t, "influx.json"))
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

// zabbixBackend serves item.get and history.get from the fixtures; it wants
// the bearer token of Zabbix 6.4 and later.
func zabbixBackend(t *testing.T) (*httptest.Server, *recorder) {
	t.Helper()
	rec := &recorder{}
	var items []map[string]string
	testutil.Require(t, json.Unmarshal(fixture(t, "zabbix_items.json"), &items) == nil)
	var history []map[string]string
	testutil.Require(t, json.Unmarshal(fixture(t, "zabbix_history.json"), &history) == nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"` // [] for apiinfo.version
			ID     int             `json:"id"`
		}
		testutil.Require(t, json.Unmarshal(body, &req) == nil, string(body))
		var p struct {
			Host    string            `json:"host"`
			Filter  map[string]string `json:"filter"`
			ItemIDs []string          `json:"itemids"`
		}
		_ = json.Unmarshal(req.Params, &p) // not an object for apiinfo.version
		var result any
		switch req.Method {
		case "apiinfo.version":
			result = "6.4.0"
		case "item.get":
			rec.add(r.URL.Path, p.Host+":"+p.Filter["key_"], r.Header.Get("Authorization"), "")
			out := []map[string]string{}
			for _, it := range items {
				if it["host"] == p.Host && it["key_"] == p.Filter["key_"] {
					out = append(out, it)
				}
			}
			result = out
		case "history.get":
			rec.add(r.URL.Path, "history", r.Header.Get("Authorization"), "")
			out := []map[string]string{}
			for _, h := range history {
				if slices.Contains(p.ItemIDs, h["itemid"]) {
					out = append(out, h)
				}
			}
			result = out
		default:
			http.Error(w, "unexpected method "+req.Method, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "result": result, "id": req.ID})
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

// rangeOf runs the range query of binding i (the sparkline of the tile) and
// returns the points of the first series.
func rangeOf(t *testing.T, tl config.Tile, srcs map[string]source.Instant, i int) []source.Point {
	t.Helper()
	testutil.Require(t, tl.Sparkline, "tile has no sparkline")
	b := tl.Values[i]
	r, ok := srcs[b.Source].(source.Ranger)
	testutil.Require(t, ok, "source of", b.Label, "cannot run range queries")
	series, err := r.Range(t.Context(), b.Query, rangeStart, rangeEnd, rangeStep)
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(series) > 0, "no series")
	return series[0].Points
}

func pointValues(pts []source.Point) []float64 {
	var out []float64
	for _, p := range pts {
		if p.V != nil {
			out = append(out, *p.V)
		}
	}
	return out
}

func eqFloats(t *testing.T, got []float64, want ...float64) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("points = %v, want %v", got, want)
	}
}

func allEqual(t *testing.T, got map[string]string, want string, n int) {
	t.Helper()
	if len(got) != n {
		t.Fatalf("values = %v, want %d entries", got, n)
	}
	for l, v := range got {
		if v != want {
			t.Errorf("%s = %q, want %q", l, v, want)
		}
	}
}

// promTile loads a Prometheus-backed family variant; extra is appended to the
// params (each line indented by two spaces).
func promTile(t *testing.T, tpl, url, extra string, env map[string]string) (config.Tile, map[string]source.Instant) {
	t.Helper()
	return load(t, "template: "+tpl+"\nparams:\n  url: "+url+"\n"+extra, env)
}

const (
	nodeSel   = `job="node",instance=~"nas01(:[0-9]+)?"`
	cadSel    = `job="cadvisor",instance=~"docker01(:[0-9]+)?",name!=""`
	ifSel     = `job="snmp",instance=~"192.0.2.10(:[0-9]+)?",ifName="eth0"`
	tokenName = "EZDASH_SECRET_MON"
)

func TestHostPrometheus(t *testing.T) {
	srv, rec := promBackend(t)
	tl, srcs := promTile(t, "host-prometheus", srv.URL, "  host: nas01\n", nil)
	allEqual(t, values(t, tl, srcs), "42", 3)
	wantQueries(t, rec.queries(),
		`100 * (1 - avg(rate(node_cpu_seconds_total{job="node",instance=~"nas01(:[0-9]+)?",mode="idle"}[5m])))`,
		`100 * (1 - node_memory_MemAvailable_bytes{`+nodeSel+`} / node_memory_MemTotal_bytes{`+nodeSel+`})`,
		`node_load1{`+nodeSel+`}`)
	testutil.Eq(t, tl.Title, "nas01")
	testutil.Eq(t, tl.Widget, "stat")

	eqFloats(t, pointValues(rangeOf(t, tl, srcs, 0)), 40, 41, 42)
	path, q, _, _ := rec.last()
	testutil.Eq(t, path, "/api/v1/query_range")
	testutil.Eq(t, q, tl.Values[0].Query)
}

func TestHostPrometheusJobAndToken(t *testing.T) {
	srv, rec := promBackend(t)
	tl, srcs := promTile(t, "host-prometheus", srv.URL, "  host: nas01\n  job: node-exporter\n  token: \"${"+tokenName+"}\"\n",
		map[string]string{tokenName: goodToken})
	values(t, tl, srcs)
	for _, q := range rec.queries() {
		if !strings.Contains(q, `job="node-exporter"`) {
			t.Errorf("job param not used: %s", q)
		}
	}
	for _, a := range rec.auth {
		testutil.Eq(t, a, "Bearer "+goodToken)
	}
}

func TestHostInflux(t *testing.T) {
	srv, rec := influxBackend(t)
	tl, srcs := load(t, "template: host-influx\nparams:\n  url: "+srv.URL+"\n  host: nas01\n", nil)
	allEqual(t, values(t, tl, srcs), "42.5", 3)
	wantQueries(t, rec.queries(),
		`SELECT 100 - mean("usage_idle") FROM "cpu" WHERE "cpu" = 'cpu-total' AND "host" = 'nas01' AND time > now() - 10m GROUP BY time(1m)`,
		`SELECT mean("used_percent") FROM "mem" WHERE "host" = 'nas01' AND time > now() - 10m GROUP BY time(1m)`,
		`SELECT mean("load1") FROM "system" WHERE "host" = 'nas01' AND time > now() - 10m GROUP BY time(1m)`)
	for i, db := range rec.db {
		if db != "telegraf" || rec.auth[i] != "" {
			t.Errorf("db %q, Authorization %q: want telegraf and none", db, rec.auth[i])
		}
	}

	pts := rangeOf(t, tl, srcs, 0)
	eqFloats(t, pointValues(pts), 40, 41.5, 42.5)
	testutil.Eq(t, len(pts), 4)
	_, q, _, _ := rec.last()
	testutil.Eq(t, q, `SELECT 100 - mean("usage_idle") FROM "cpu" WHERE "cpu" = 'cpu-total' AND "host" = 'nas01' AND time >= 1700000000s AND time <= 1700000180s GROUP BY time(60s)`)
}

func TestInfluxDatabaseAndToken(t *testing.T) {
	srv, rec := influxBackend(t)
	tl, srcs := load(t, "template: host-influx\nparams:\n  url: "+srv.URL+"\n  host: nas01\n  database: metrics\n  token: \"${"+tokenName+"}\"\n",
		map[string]string{tokenName: goodToken})
	values(t, tl, srcs)
	for i, db := range rec.db {
		if db != "metrics" || rec.auth[i] != "Token "+goodToken {
			t.Errorf("db %q, Authorization %q", db, rec.auth[i])
		}
	}
}

func TestKubernetesClusterInfluxVariant(t *testing.T) {
	srv, rec := influxBackend(t)
	tl, srcs := load(t, "template: kubernetes-cluster-influx\nparams:\n  url: "+srv.URL+"\n", nil)
	got := values(t, tl, srcs)
	allEqual(t, got, "42.5", 5)
	qs := rec.queries()
	testutil.Eq(t, len(qs), 5)
	want := []string{
		`SELECT count("r") FROM (SELECT last("status_condition") AS "r" FROM "kubernetes_node" WHERE "condition" = 'Ready' AND "status" = 'True' AND time > now() - 10m GROUP BY "node_name", time(1m)) WHERE time > now() - 10m GROUP BY time(1m)`,
		`SELECT count("r") FROM (SELECT last("state_code") AS "r" FROM "kubernetes_pod_container" WHERE "phase" = 'Running' AND time > now() - 10m GROUP BY "namespace", "pod_name", time(1m)) WHERE time > now() - 10m GROUP BY time(1m)`,
		`SELECT sum("r") FROM (SELECT last("restarts_total") AS "r" FROM "kubernetes_pod_container" WHERE time > now() - 10m GROUP BY "namespace", "pod_name", "container_name", time(1m)) WHERE time > now() - 10m GROUP BY time(1m)`,
		`SELECT 100 - mean("usage_idle") FROM "cpu" WHERE "cpu" = 'cpu-total' AND time > now() - 10m GROUP BY time(1m)`,
		`SELECT mean("used_percent") FROM "mem" WHERE time > now() - 10m GROUP BY time(1m)`,
	}
	wantQueries(t, qs, want...)
	testutil.Eq(t, tl.Widget, "list")

	eqFloats(t, pointValues(rangeOf(t, tl, srcs, 0)), 40, 41.5, 42.5)
	_, q, _, _ := rec.last()
	testutil.Require(t, strings.Contains(q, "time >= 1700000000s AND time <= 1700000180s") && strings.Contains(q, "time(60s)"), q)
	testutil.Require(t, !strings.Contains(q, "$"), q)
}

func TestKubernetesClusterPrometheusSparkline(t *testing.T) {
	srv, rec := promBackend(t)
	tl, srcs := promTile(t, "kubernetes-cluster-prometheus", srv.URL, "", nil)
	allEqual(t, values(t, tl, srcs), "42", 5)
	eqFloats(t, pointValues(rangeOf(t, tl, srcs, 3)), 40, 41, 42)
	path, q, _, _ := rec.last()
	testutil.Eq(t, path, "/api/v1/query_range")
	testutil.Eq(t, q, `100 * (1 - avg(rate(node_cpu_seconds_total{mode="idle"}[5m])))`)
}

func TestDockerContainersPrometheus(t *testing.T) {
	srv, rec := promBackend(t)
	tl, srcs := promTile(t, "docker-containers-prometheus", srv.URL, "  host: docker01\n", nil)
	allEqual(t, values(t, tl, srcs), "42", 3)
	wantQueries(t, rec.queries(),
		`count((time() - container_last_seen{`+cadSel+`}) < 120)`,
		`100 * sum(rate(container_cpu_usage_seconds_total{`+cadSel+`}[5m]))`,
		`sum(container_memory_working_set_bytes{`+cadSel+`})`)
	testutil.Eq(t, tl.Values[2].Unit, "bbytes")

	eqFloats(t, pointValues(rangeOf(t, tl, srcs, 1)), 40, 41, 42)
	path, _, _, _ := rec.last()
	testutil.Eq(t, path, "/api/v1/query_range")
}

func TestDockerContainersInflux(t *testing.T) {
	srv, rec := influxBackend(t)
	tl, srcs := load(t, "template: docker-containers-influx\nparams:\n  url: "+srv.URL+"\n  host: docker01\n", nil)
	allEqual(t, values(t, tl, srcs), "42.5", 3)
	wantQueries(t, rec.queries(),
		`SELECT mean("n_containers_running") FROM "docker" WHERE "host" = 'docker01' AND time > now() - 10m GROUP BY time(1m)`,
		`SELECT sum("c") FROM (SELECT mean("usage_percent") AS "c" FROM "docker_container_cpu" WHERE "host" = 'docker01' AND "cpu" = 'cpu-total' AND time > now() - 10m GROUP BY "container_name", time(1m)) WHERE time > now() - 10m GROUP BY time(1m)`,
		`SELECT sum("m") FROM (SELECT mean("usage") AS "m" FROM "docker_container_mem" WHERE "host" = 'docker01' AND time > now() - 10m GROUP BY "container_name", time(1m)) WHERE time > now() - 10m GROUP BY time(1m)`)

	eqFloats(t, pointValues(rangeOf(t, tl, srcs, 2)), 40, 41.5, 42.5)
	_, q, _, _ := rec.last()
	testutil.Require(t, strings.Contains(q, `"docker_container_mem"`) && strings.Contains(q, "time(60s)"), q)
}

func TestInterfacesPrometheus(t *testing.T) {
	srv, rec := promBackend(t)
	tl, srcs := promTile(t, "interfaces-prometheus", srv.URL, "  host: 192.0.2.10\n  interface: eth0\n", nil)
	allEqual(t, values(t, tl, srcs), "42", 4)
	wantQueries(t, rec.queries(),
		`ifOperStatus{`+ifSel+`}`,
		`rate(ifHCInOctets{`+ifSel+`}[5m]) * 8`,
		`rate(ifHCOutOctets{`+ifSel+`}[5m]) * 8`,
		`rate(ifInErrors{`+ifSel+`}[5m])`)
	testutil.Eq(t, tl.Title, "192.0.2.10 eth0")

	eqFloats(t, pointValues(rangeOf(t, tl, srcs, 1)), 40, 41, 42)
	path, q, _, _ := rec.last()
	testutil.Eq(t, path, "/api/v1/query_range")
	testutil.Eq(t, q, tl.Values[1].Query)
}

func TestInterfacesInflux(t *testing.T) {
	srv, rec := influxBackend(t)
	tl, srcs := load(t, "template: interfaces-influx\nparams:\n  url: "+srv.URL+"\n  host: nas01\n  interface: eth0\n", nil)
	allEqual(t, values(t, tl, srcs), "42.5", 4)
	wantQueries(t, rec.queries(),
		`SELECT non_negative_derivative(mean("bytes_recv"), 1s) * 8 FROM "net" WHERE "host" = 'nas01' AND "interface" = 'eth0' AND time > now() - 10m GROUP BY time(1m)`,
		`SELECT non_negative_derivative(mean("bytes_sent"), 1s) * 8 FROM "net" WHERE "host" = 'nas01' AND "interface" = 'eth0' AND time > now() - 10m GROUP BY time(1m)`,
		`SELECT non_negative_derivative(mean("err_in"), 1s) FROM "net" WHERE "host" = 'nas01' AND "interface" = 'eth0' AND time > now() - 10m GROUP BY time(1m)`,
		`SELECT non_negative_derivative(mean("drop_in"), 1s) FROM "net" WHERE "host" = 'nas01' AND "interface" = 'eth0' AND time > now() - 10m GROUP BY time(1m)`)

	eqFloats(t, pointValues(rangeOf(t, tl, srcs, 0)), 40, 41.5, 42.5)
	_, q, _, _ := rec.last()
	testutil.Require(t, strings.Contains(q, `"bytes_recv"`) && strings.Contains(q, "time(60s)"), q)
}

func TestInterfacesZabbix(t *testing.T) {
	srv, rec := zabbixBackend(t)
	tile := "template: interfaces-zabbix\nparams:\n  url: " + srv.URL + "\n  token: \"${" + tokenName + "}\"\n  host: nas01\n  interface: eth0\n"
	tl, srcs := load(t, tile, map[string]string{tokenName: goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Link": "6", "In": "8000000", "Out": "2000000", "Errors": "0.5"})
	wantQueries(t, rec.queries(),
		`nas01:vfs.file.contents["/sys/class/net/eth0/operstate"]`,
		`nas01:net.if.in["eth0"]`,
		`nas01:net.if.out["eth0"]`,
		`nas01:net.if.in["eth0",errors]`)
	for _, a := range rec.auth {
		testutil.Eq(t, a, "Bearer "+goodToken)
	}

	eqFloats(t, pointValues(rangeOf(t, tl, srcs, 1)), 7000000, 8000000, 9000000)
}

func TestZabbixHostLoad(t *testing.T) {
	srv, rec := zabbixBackend(t)
	tl, srcs := load(t, "template: zabbix-host\nparams:\n  url: "+srv.URL+"\n  token: \"${"+tokenName+"}\"\n  host: nas01\n",
		map[string]string{tokenName: goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"CPU": "12.5", "RAM": "48.25", "Load": "0.75"})
	wantQueries(t, rec.queries(), "nas01:system.cpu.util", "nas01:vm.memory.utilization", "nas01:system.cpu.load[all,avg1]")
	eqFloats(t, pointValues(rangeOf(t, tl, srcs, 0)), 10, 12.5)
}

func TestFamilyHints(t *testing.T) {
	for tpl, params := range map[string]string{
		"host-prometheus":              "  host: h\n",
		"host-influx":                  "  host: h\n",
		"kubernetes-cluster-influx":    "",
		"docker-containers-prometheus": "  host: h\n",
		"docker-containers-influx":     "  host: h\n",
		"interfaces-prometheus":        "  host: h\n  interface: i\n",
		"interfaces-zabbix":            "  token: \"${" + tokenName + "}\"\n  host: h\n  interface: i\n",
		"interfaces-influx":            "  host: h\n  interface: i\n",
	} {
		tl, _ := load(t, "template: "+tpl+"\nparams:\n  url: http://mon.home.example:9090\n"+params, map[string]string{tokenName: goodToken})
		if tl.Hints["no_value"] == "" {
			t.Errorf("%s: no no_value hint", tpl)
		}
	}
}

// backendSpecific lists the params that exist in one backend only.
var backendSpecific = []string{"job", "database", "key"}

// familyExceptions lists, per template, the required params that differ from
// the rest of its family on purpose.
var familyExceptions = map[string][]string{
	"zabbix-host":       {"token"}, // the Zabbix API always needs a token
	"interfaces-zabbix": {"token"},
	"netdata-host":      {"host"}, // a Netdata agent is the host
	"host-glances":      {"host"}, // a Glances server is the host
}

// TestFamilyParamsConsistent requires that all variants of a family share the
// shape of their params: the same required set (backend-specific params and
// listed exceptions aside), url, token (secret) and title everywhere.
func TestFamilyParamsConsistent(t *testing.T) {
	list, errs := config.ListTemplates(t.TempDir())
	testutil.Require(t, len(errs) == 0, errs)
	families := map[string][]config.TemplateInfo{}
	for _, ti := range list {
		if ti.Family != "" {
			families[ti.Family] = append(families[ti.Family], ti)
		}
	}
	for _, f := range []string{"host", "kubernetes-cluster", "docker-containers", "interfaces"} {
		testutil.Require(t, len(families[f]) >= 2, "family", f, "has fewer than two variants")
	}
	for fam, vs := range families {
		// The reference set comes from a variant without exceptions.
		slices.SortStableFunc(vs, func(a, b config.TemplateInfo) int {
			return len(familyExceptions[a.Name]) - len(familyExceptions[b.Name])
		})
		t.Run(fam, func(t *testing.T) {
			var ref []string
			for _, v := range vs {
				req, have := map[string]config.ParamInfo{}, map[string]config.ParamInfo{}
				for _, p := range v.Params {
					have[p.Name] = p
					if p.Required && !slices.Contains(backendSpecific, p.Name) {
						req[p.Name] = p
					}
				}
				for _, name := range []string{"url", "token", "title"} {
					p, ok := have[name]
					testutil.Require(t, ok, v.Name, "has no param", name)
					testutil.Eq(t, p.Secret, name == "token")
				}
				var set []string
				for name := range req {
					if !slices.Contains(familyExceptions[v.Name], name) {
						set = append(set, name)
					}
				}
				slices.Sort(set)
				// A variant that lacks a param its family requires must list it as an exception.
				if ref == nil {
					ref = set
					continue
				}
				got := slices.Clone(set)
				for _, ex := range familyExceptions[v.Name] {
					if !slices.Contains(ref, ex) {
						continue
					}
					if _, ok := req[ex]; !ok {
						got = append(got, ex) // the exception is a param the variant omits
					}
				}
				slices.Sort(got)
				testutil.Eq(t, got, ref)
			}
		})
	}
	// Every exception still describes a difference.
	for name := range familyExceptions {
		found := false
		for _, ti := range list {
			found = found || ti.Name == name
		}
		testutil.Require(t, found, "exception for unknown template", name)
	}
}

// statusOf returns the engine status of the value labelled label of tile tl
// when the source answered v: it applies the template's warn, crit and below
// to v exactly as the engine does.
func statusOf(t *testing.T, tl config.Tile, label string, v float64) string {
	t.Helper()
	for _, b := range tl.Values {
		if b.Label == label {
			return engine.ValueStatus(b, &v)
		}
	}
	t.Fatalf("tile %q has no value %q", tl.Title, label)
	return ""
}

func TestHostPrometheusDistinctValues(t *testing.T) {
	srv, _ := promBackendBy(t, map[string]float64{"node_cpu_seconds_total": 11, "node_memory_MemAvailable_bytes": 22, "node_load1": 33})
	tl, srcs := promTile(t, "host-prometheus", srv.URL, "  host: nas01\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"CPU": "11", "RAM": "22", "Load": "33"})
}

func TestHostInfluxDistinctValues(t *testing.T) {
	srv, _ := influxBackendBy(t, map[string]float64{`"cpu"`: 11, `"mem"`: 22, `"system"`: 33})
	tl, srcs := load(t, "template: host-influx\nparams:\n  url: "+srv.URL+"\n  host: nas01\n", nil)
	eqMap(t, values(t, tl, srcs), map[string]string{"CPU": "11", "RAM": "22", "Load": "33"})
}

func TestInterfaceLinkThresholds(t *testing.T) {
	// Prometheus ifOperStatus: 1 up, 2 down.
	for v, want := range map[float64]string{1: "ok", 2: "error"} {
		srv, _ := promBackendBy(t, map[string]float64{"ifOperStatus": v})
		tl, srcs := promTile(t, "interfaces-prometheus", srv.URL, "  host: 192.0.2.10\n  interface: eth0\n", nil)
		got := values(t, tl, srcs)["Link"]
		testutil.Eq(t, got, strconv.FormatFloat(v, 'f', -1, 64))
		testutil.Eq(t, statusOf(t, tl, "Link", v), want)
	}
	// Zabbix operstate: 6 up, 2 down, 0 unknown.
	tl, _ := load(t, "template: interfaces-zabbix\nparams:\n  url: http://zbx.home.example\n  token: \"${"+tokenName+"}\"\n  host: nas01\n  interface: eth0\n",
		map[string]string{tokenName: goodToken})
	for v, want := range map[float64]string{6: "ok", 2: "error", 0: "error"} {
		testutil.Eq(t, statusOf(t, tl, "Link", v), want)
	}
}

func TestArrHealthIssuesThreshold(t *testing.T) {
	for _, tpl := range []string{"sonarr", "radarr"} {
		tl, _ := load(t, "template: "+tpl+"\nparams:\n  url: http://arr.home.example\n  api_key: \"${"+tokenName+"}\"\n",
			map[string]string{tokenName: goodToken})
		testutil.Eq(t, statusOf(t, tl, "Health issues", 0), "ok")
		testutil.Eq(t, statusOf(t, tl, "Health issues", 1), "warn")
	}
}
