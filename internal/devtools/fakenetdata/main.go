// Command fakenetdata is a development-only fake Netdata agent. It answers
// GET /api/v1/data for a few charts with smooth, deterministic sine-based data
// so the netdata source can be developed without a real agent (see `just dev`).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"hash/fnv"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type dim struct {
	name      string
	base, amp float64
	neg       bool // reported negative (e.g. outgoing traffic)
}

type chart struct {
	dims  []dim
	total float64 // if > 0, dimensions are scaled to sum to total
}

var charts = map[string]chart{
	"system.cpu":  {dims: []dim{{"user", 18, 10, false}, {"system", 7, 4, false}, {"iowait", 2, 1.5, false}}},
	"system.ram":  {dims: []dim{{"free", 40, 10, false}, {"used", 35, 8, false}, {"cached", 20, 5, false}, {"buffers", 3, 1, false}}, total: 16384},
	"system.load": {dims: []dim{{"load1", 0.8, 0.5, false}, {"load5", 0.7, 0.3, false}, {"load15", 0.6, 0.2, false}}},
	"net.eth0":    {dims: []dim{{"received", 30000, 20000, false}, {"sent", 8000, 5000, true}}},
}

// maxPoints caps the rows of one data response (Netdata does the same).
const maxPoints int64 = 11000

func (d dim) at(chartID string, t float64) float64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(chartID + "/" + d.name))
	sum := h.Sum64()
	phase := float64(sum%6283) / 1000
	period := float64(1800 + (sum>>16)%5400)
	x := 2 * math.Pi * t / period
	v := d.base + d.amp*(0.6*math.Sin(x+phase)+0.3*math.Sin(2.3*x+2*phase)+0.1*math.Sin(7.1*x+phase))
	return math.Max(0, v)
}

// row returns the values of the selected dimensions at time t. With pct each
// value is its share of the sum of |v| over ALL dimensions of the chart.
func (c chart) row(id string, sel []dim, t float64, abs, pct bool) []any {
	raw := make([]float64, len(c.dims))
	var all float64
	for i, d := range c.dims {
		raw[i] = d.at(id, t)
		all += raw[i]
	}
	// value is the reported (scaled, signed) value of d.
	value := func(d dim, v float64) float64 {
		if c.total > 0 && all > 0 {
			v = v / all * c.total
		}
		if d.neg {
			v = -v
		}
		return v
	}
	var denom float64
	for i, d := range c.dims {
		denom += math.Abs(value(d, raw[i]))
	}
	out := make([]any, 0, len(sel)+1)
	out = append(out, int64(t))
	for _, d := range sel {
		v := value(d, d.at(id, t))
		if pct && denom > 0 {
			v = v / denom * 100
		}
		if abs {
			v = math.Abs(v)
		}
		out = append(out, math.Round(v*1000)/1000)
	}
	return out
}

func text(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(code)
	_, _ = fmt.Fprint(w, msg)
}

// timeArg resolves after/before: negative values are seconds before now,
// positive ones absolute unix times, empty/0 means def.
func timeArg(s string, now, def int64) (int64, bool) {
	if s == "" {
		return def, true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	switch {
	case n < 0:
		return now + n, true
	case n == 0:
		return def, true
	}
	return n, true
}

func handleData(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := q.Get("chart")
	c, ok := charts[id]
	if !ok {
		text(w, http.StatusNotFound, "Chart is not found: "+id)
		return
	}
	sel := c.dims
	if ds := q.Get("dimensions"); ds != "" {
		sel = nil
		for _, name := range strings.FieldsFunc(ds, func(r rune) bool { return r == '|' || r == ',' }) {
			for _, d := range c.dims {
				if d.name == name {
					sel = append(sel, d)
				}
			}
		}
		if len(sel) == 0 {
			text(w, http.StatusBadRequest, "No dimensions match: "+ds)
			return
		}
	}
	now := time.Now().Unix()
	before, ok1 := timeArg(q.Get("before"), now, now)
	after, ok2 := timeArg(q.Get("after"), now, before-3600)
	points, err := strconv.ParseInt(q.Get("points"), 10, 64)
	if q.Get("points") == "" {
		points, err = 60, nil
	}
	if !ok1 || !ok2 || err != nil || points < 1 || before <= after {
		text(w, http.StatusBadRequest, "invalid after/before/points")
		return
	}
	if points > maxPoints {
		points = maxPoints
	}
	step := (before - after) / points
	if step < 1 {
		step = 1
		points = before - after
	}
	if points > maxPoints {
		points = maxPoints
	}
	opts := "," + q.Get("options") + ","
	abs, pct := strings.Contains(opts, ",abs,"), strings.Contains(opts, ",percentage,")

	labels := []string{"time"}
	for _, d := range sel {
		labels = append(labels, d.name)
	}
	data := make([][]any, 0, points)
	for i := int64(0); i < points; i++ { // newest first
		data = append(data, c.row(id, sel, float64(before-i*step), abs, pct))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"api": 1, "id": id, "name": id, "update_every": 1,
		"after": after, "before": before,
		"labels": labels, "data": data,
	})
}

func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/data", handleData)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("fakenetdata ok\n"))
	})
	return mux
}

func main() {
	addr := flag.String("addr", ":9097", "listen address")
	flag.Parse()
	log.Printf("fakenetdata listening on %s", *addr)
	srv := &http.Server{Addr: *addr, Handler: handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
