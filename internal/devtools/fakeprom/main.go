// Command fakeprom is a development-only fake Prometheus API. It answers
// /api/v1/query and /api/v1/query_range for any query with smooth, sine-based
// data that is deterministic per query string, so the frontend can be developed
// without a real Prometheus (see `just dev` and examples/dev).
//
// Scale hint: a PromQL comment "# fake <base> <amplitude>" at the end of the
// query sets the centre and amplitude of the curve (default 50 30), e.g.
//
//	rate(wan_in_bits[5m]) # fake 180e6 70e6
//
// Real Prometheus ignores the comment. Values never go below 0.
package main

import (
	"encoding/json"
	"flag"
	"hash/fnv"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

var hintRe = regexp.MustCompile(`#\s*fake\s+([-+0-9.eE]+)\s+([-+0-9.eE]+)`)

// curve is the deterministic signal of one query.
type curve struct {
	base, amp float64
	phase     float64
	period    float64 // seconds
}

func curveFor(q string) curve {
	h := fnv.New64a()
	_, _ = h.Write([]byte(q))
	sum := h.Sum64()
	c := curve{base: 50, amp: 30}
	if m := hintRe.FindStringSubmatch(q); m != nil {
		if b, err := strconv.ParseFloat(m[1], 64); err == nil {
			c.base = b
		}
		if a, err := strconv.ParseFloat(m[2], 64); err == nil {
			c.amp = a
		}
	}
	c.phase = float64(sum%6283) / 1000          // 0..2π
	c.period = float64(1800 + (sum>>16)%(5400)) // 30..120 min
	return c
}

func (c curve) at(t float64) float64 {
	x := 2 * math.Pi * t / c.period
	v := c.base + c.amp*(0.6*math.Sin(x+c.phase)+0.3*math.Sin(2.3*x+2*c.phase)+0.1*math.Sin(7.1*x+c.phase))
	return math.Max(0, v)
}

func fmtVal(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"status": "error", "errorType": "bad_data", "error": msg})
}

func param(r *http.Request, k string) string {
	if err := r.ParseForm(); err != nil {
		return ""
	}
	return r.Form.Get(k)
}

func parseTime(s string, def time.Time) (float64, bool) {
	if s == "" {
		return float64(def.UnixMilli()) / 1000, true
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

func handleQuery(w http.ResponseWriter, r *http.Request) {
	q := param(r, "query")
	if q == "" {
		fail(w, "missing query")
		return
	}
	t, ok := parseTime(param(r, "time"), time.Now())
	if !ok {
		fail(w, "invalid time")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "success",
		"data": map[string]any{
			"resultType": "vector",
			"result": []any{map[string]any{
				"metric": map[string]string{},
				"value":  []any{t, fmtVal(curveFor(q).at(t))},
			}},
		},
	})
}

func handleQueryRange(w http.ResponseWriter, r *http.Request) {
	q := param(r, "query")
	if q == "" {
		fail(w, "missing query")
		return
	}
	now := time.Now()
	start, ok1 := parseTime(param(r, "start"), now.Add(-time.Hour))
	end, ok2 := parseTime(param(r, "end"), now)
	step, err := strconv.ParseFloat(param(r, "step"), 64)
	if !ok1 || !ok2 || err != nil || step <= 0 || end < start {
		fail(w, "invalid start/end/step")
		return
	}
	if (end-start)/step > 11000 {
		fail(w, "exceeded maximum resolution of 11,000 points per timeseries")
		return
	}
	c := curveFor(q)
	vals := [][]any{}
	for t := math.Ceil(start/step) * step; t <= end; t += step {
		vals = append(vals, []any{t, fmtVal(c.at(t))})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "success",
		"data": map[string]any{
			"resultType": "matrix",
			"result":     []any{map[string]any{"metric": map[string]string{}, "values": vals}},
		},
	})
}

func main() {
	addr := flag.String("addr", ":9099", "listen address")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/query", handleQuery)
	mux.HandleFunc("/api/v1/query_range", handleQueryRange)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("fakeprom ok\n"))
	})

	log.Printf("fakeprom listening on %s", *addr)
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
