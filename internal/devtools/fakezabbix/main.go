// Command fakezabbix is a development-only fake Zabbix JSON-RPC API (version
// 7.0.6, Bearer auth). It serves two hosts with a handful of items and smooth,
// deterministic sine-based history so the zabbix source can be developed
// without a real Zabbix server (see `just dev` and examples/dev).
package main

import (
	"encoding/json"
	"flag"
	"hash/fnv"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type itemDef struct {
	key, name, units string
	valueType        string // Zabbix value_type: 0 float, 1 char, 3 unsigned
	base, amp        float64
}

var itemDefs = []itemDef{
	{"system.cpu.util", "CPU utilization", "%", "0", 35, 25},
	{"vm.memory.utilization", "Memory utilization", "%", "0", 60, 10},
	{`net.if.in["eth0"]`, "Interface eth0: Bits received", "bps", "3", 40e6, 30e6},
	{"system.uptime", "System uptime", "s", "3", 0, 0},
	{"agent.version", "Zabbix agent version", "", "1", 0, 0},
}

var hosts = []string{"nas01", "pve01"}

const bootTime = 1_700_000_000 // fixed so system.uptime grows monotonically

type item struct {
	id   string
	host string
	def  itemDef
}

func allItems() []item {
	var out []item
	for hi, h := range hosts {
		for di, d := range itemDefs {
			out = append(out, item{id: strconv.Itoa(10000 + hi*100 + di), host: h, def: d})
		}
	}
	return out
}

// value is the deterministic signal of an item at unix time t; never < 0.
func (it item) value(t float64) float64 {
	if it.def.key == "system.uptime" {
		return math.Max(0, t-bootTime)
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(it.host + "/" + it.def.key))
	sum := h.Sum64()
	phase := float64(sum%6283) / 1000
	period := float64(1800 + (sum>>16)%5400)
	x := 2 * math.Pi * t / period
	v := it.def.base + it.def.amp*(0.6*math.Sin(x+phase)+0.3*math.Sin(2.3*x+2*phase)+0.1*math.Sin(7.1*x+phase))
	return math.Max(0, v)
}

func (it item) text(t float64) string {
	if it.def.valueType == "1" {
		return "7.0.6"
	}
	v := it.value(t)
	if it.def.valueType == "3" {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', 3, 64)
}

type rpcRequest struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	ID     any             `json:"id"`
}

func reply(w http.ResponseWriter, id any, result any, rpcErr map[string]any) {
	resp := map[string]any{"jsonrpc": "2.0", "id": id}
	if rpcErr != nil {
		resp["error"] = rpcErr
	} else {
		resp["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func errObj(code int, msg, data string) map[string]any {
	return map[string]any{"code": code, "message": msg, "data": data}
}

// stringField reads params[a][b] as a string.
func stringField(p map[string]any, a, b string) string {
	m, _ := p[a].(map[string]any)
	s, _ := m[b].(string)
	return s
}

func idSet(p map[string]any) map[string]bool {
	set := map[string]bool{}
	list, _ := p["itemids"].([]any)
	for _, v := range list {
		if s, ok := v.(string); ok {
			set[s] = true
		}
	}
	return set
}

func num(p map[string]any, k string, def int64) int64 {
	f, ok := p[k].(float64)
	if !ok {
		return def
	}
	return int64(f)
}

func itemGet(p map[string]any) []any {
	host, _ := p["host"].(string)
	filter := stringField(p, "filter", "key_")
	search := stringField(p, "search", "key_")
	wild, _ := p["searchWildcardsEnabled"].(bool)
	now := float64(time.Now().Unix())
	out := []any{}
	for _, it := range allItems() {
		if host != "" && it.host != host {
			continue
		}
		if filter != "" && it.def.key != filter {
			continue
		}
		if search != "" && !matchSearch(it.def.key, search, wild) {
			continue
		}
		out = append(out, map[string]any{
			"itemid": it.id, "name": it.def.name, "key_": it.def.key,
			"value_type": it.def.valueType, "units": it.def.units,
			"lastvalue": it.text(now), "lastclock": strconv.FormatInt(int64(now), 10),
		})
	}
	return out
}

// matchSearch mimics item.get search: case-insensitive substring, or with
// wildcards enabled "*" matches any run of characters.
func matchSearch(key, pat string, wild bool) bool {
	key, pat = strings.ToLower(key), strings.ToLower(pat)
	if !wild || !strings.Contains(pat, "*") {
		return strings.Contains(key, pat)
	}
	parts := strings.Split(pat, "*")
	pos := 0
	for i, part := range parts {
		idx := strings.Index(key[pos:], part)
		if idx < 0 || (i == 0 && idx != 0 && part != "") {
			return false
		}
		pos += idx + len(part)
	}
	return true
}

func historyGet(p map[string]any) []any {
	typ := strconv.FormatInt(num(p, "history", 0), 10)
	from, till := num(p, "time_from", 0), num(p, "time_till", time.Now().Unix())
	ids := idSet(p)
	out := []any{}
	if till-from > 7*24*3600 {
		till = from + 7*24*3600 // keep dev responses small
	}
	for _, it := range allItems() {
		if !ids[it.id] || it.def.valueType != typ {
			continue
		}
		for t := (from + 59) / 60 * 60; t <= till; t += 60 {
			out = append(out, map[string]any{"itemid": it.id, "clock": strconv.FormatInt(t, 10), "ns": "0", "value": it.text(float64(t))})
		}
	}
	return out
}

func trendGet(p map[string]any) []any {
	from, till := num(p, "time_from", 0), num(p, "time_till", time.Now().Unix())
	ids := idSet(p)
	out := []any{}
	for _, it := range allItems() {
		if !ids[it.id] {
			continue
		}
		for t := (from + 3599) / 3600 * 3600; t <= till; t += 3600 {
			out = append(out, map[string]any{"itemid": it.id, "clock": strconv.FormatInt(t, 10), "num": "60", "value_avg": it.text(float64(t))})
		}
	}
	return out
}

// handler serves POST /api_jsonrpc.php; every method except apiinfo.version
// requires "Authorization: Bearer <token>".
func handler(token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api_jsonrpc.php", func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			reply(w, nil, nil, errObj(-32700, "Parse error.", "Invalid JSON."))
			return
		}
		if req.Method == "apiinfo.version" {
			reply(w, req.ID, "7.0.6", nil)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			reply(w, req.ID, nil, errObj(-32602, "Invalid params.", "Not authorized."))
			return
		}
		var p map[string]any
		_ = json.Unmarshal(req.Params, &p)
		switch req.Method {
		case "item.get":
			reply(w, req.ID, itemGet(p), nil)
		case "history.get":
			reply(w, req.ID, historyGet(p), nil)
		case "trend.get":
			reply(w, req.ID, trendGet(p), nil)
		default:
			reply(w, req.ID, nil, errObj(-32601, "Method not found.", "Incorrect method \""+req.Method+"\"."))
		}
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("fakezabbix ok\n"))
	})
	return mux
}

func main() {
	addr := flag.String("addr", ":9098", "listen address")
	token := flag.String("token", "dev-token", "accepted Bearer token")
	flag.Parse()
	log.Printf("fakezabbix listening on %s", *addr)
	srv := &http.Server{Addr: *addr, Handler: handler(*token), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
