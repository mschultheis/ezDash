// Command fakeinflux is a development-only fake InfluxDB. It answers
// GET /query (InfluxQL) for a few measurements with smooth, deterministic
// sine-based data so the influxdb source can be developed without a real
// server (see `just dev`). It understands only the query shapes the dev
// dashboard uses: SELECT <agg>("field") FROM "<measurement>" [WHERE ... time
// filter ...] [GROUP BY time(<n>s|m|h)[, "host"]] and SHOW DATABASES.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"hash/fnv"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type field struct{ base, amp float64 }

// measurements maps measurement -> field -> shape. Every measurement has the
// hosts below as its "host" tag.
var measurements = map[string]map[string]field{
	"cpu": {"usage_idle": {80, 15}, "usage_user": {12, 8}},
	"mem": {"used_percent": {45, 12}},
}

var hosts = []string{"nas01", "web01"}

func (f field) at(key string, t float64) float64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	sum := h.Sum64()
	phase := float64(sum%6283) / 1000
	period := float64(1800 + (sum>>16)%5400)
	x := 2 * math.Pi * t / period
	v := f.base + f.amp*(0.7*math.Sin(x+phase)+0.3*math.Sin(2.7*x+2*phase))
	return math.Round(math.Max(0, math.Min(100, v))*1000) / 1000
}

var (
	selectRe = regexp.MustCompile(`(?is)^\s*select\s+(?:\w+\(\s*"?(\w+)"?\s*\)|"?(\w+)"?)\s+from\s+"?(\w+)"?(.*)$`)
	rangeRe  = regexp.MustCompile(`(?i)time\s*>=\s*(\d+)s\s+and\s+time\s*<=\s*(\d+)s`)
	groupRe  = regexp.MustCompile(`(?i)group\s+by\s+time\(\s*(\d+)\s*([smh])\s*\)`)
	hostRe   = regexp.MustCompile(`(?i)"?host"?\s*=\s*'([^']*)'`)
	byHostRe = regexp.MustCompile(`(?i)group\s+by[^;]*,\s*"?host"?`)
)

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}

func unit(u string) int64 {
	switch u {
	case "m":
		return 60
	case "h":
		return 3600
	}
	return 1
}

func handleQuery(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(q)), "show databases") {
		reply(w, 200, map[string]any{"results": []any{map[string]any{"statement_id": 0, "series": []any{
			map[string]any{"name": "databases", "columns": []string{"name"}, "values": [][]any{{"telegraf"}}},
		}}}})
		return
	}
	m := selectRe.FindStringSubmatch(q)
	if m == nil {
		fail(w, http.StatusBadRequest, "error parsing query: unsupported by fakeinflux")
		return
	}
	fieldName := m[1]
	if fieldName == "" {
		fieldName = m[2]
	}
	meas, ok := measurements[m[3]]
	if !ok {
		reply(w, 200, map[string]any{"results": []any{map[string]any{"statement_id": 0}}})
		return
	}
	f, ok := meas[fieldName]
	if !ok {
		fail(w, http.StatusBadRequest, "error parsing query: unknown field "+fieldName)
		return
	}
	rest := m[4]
	now := time.Now().Unix()
	start, end := now-600, now
	if rm := rangeRe.FindStringSubmatch(rest); rm != nil {
		start, _ = strconv.ParseInt(rm[1], 10, 64)
		end, _ = strconv.ParseInt(rm[2], 10, 64)
	}
	step := int64(60)
	if gm := groupRe.FindStringSubmatch(rest); gm != nil {
		n, _ := strconv.ParseInt(gm[1], 10, 64)
		step = max(n*unit(gm[2]), 1)
	}
	if end <= start || (end-start)/step > 11000 {
		fail(w, http.StatusBadRequest, "error: time range too large or empty")
		return
	}
	sel := hosts
	if hm := hostRe.FindStringSubmatch(rest); hm != nil {
		sel = nil
		for _, h := range hosts {
			if h == hm[1] {
				sel = []string{h}
			}
		}
	}
	grouped := byHostRe.MatchString(rest) || len(sel) == 1
	var series []any
	for _, h := range sel {
		var vals [][]any
		for t := start / step * step; t <= end; t += step {
			if t >= start {
				vals = append(vals, []any{t, f.at(m[3]+"/"+fieldName+"/"+h, float64(t))})
			}
		}
		series = append(series, map[string]any{
			"name": m[3], "tags": map[string]string{"host": h},
			"columns": []string{"time", fieldName}, "values": vals,
		})
		if !grouped {
			break // no GROUP BY host: Influx would merge the hosts; one series is enough here
		}
	}
	if !byHostRe.MatchString(rest) {
		for _, s := range series {
			delete(s.(map[string]any), "tags")
		}
	}
	reply(w, 200, map[string]any{"results": []any{map[string]any{"statement_id": 0, "series": series}}})
}

func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /query", handleQuery)
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "fakeinflux ok\n")
	})
	return mux
}

func main() {
	addr := flag.String("addr", ":9095", "listen address")
	flag.Parse()
	log.Printf("fakeinflux listening on %s", *addr)
	srv := &http.Server{Addr: *addr, Handler: handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
