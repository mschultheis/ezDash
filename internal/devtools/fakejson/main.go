// Command fakejson is a development-only fake JSON API for the http source.
// GET /status answers a small document with slowly moving sine values, so the
// http source, list tiles and history can be developed without a real service
// (see `just dev` and examples/dev).
package main

import (
	"encoding/json"
	"flag"
	"log"
	"math"
	"net/http"
	"time"
)

// sine returns base + amp*sin(2π t/period + phase), never below 0.
func sine(t time.Time, base, amp, periodSec, phase float64) float64 {
	x := 2*math.Pi*float64(t.UnixMilli())/1000/periodSec + phase
	return math.Max(0, math.Round((base+amp*math.Sin(x))*10)/10)
}

type item struct {
	Name string  `json:"name"`
	CPU  float64 `json:"cpu"`
	Sync string  `json:"sync"`
}

type status struct {
	CPU     float64 `json:"cpu"`
	Temp    float64 `json:"temp"`
	Version string  `json:"version"`
	Items   []item  `json:"items"`
}

func statusAt(t time.Time) status {
	return status{
		CPU:     sine(t, 45, 30, 600, 0),
		Temp:    sine(t, 52, 8, 900, 1),
		Version: "1.4.2",
		Items: []item{
			{"web", sine(t, 60, 25, 420, 0.5), "Synced"},
			{"db", sine(t, 65, 25, 540, 2), "Synced"},
			{"cache", sine(t, 25, 10, 300, 4), "OutOfSync"},
		},
	}
}

func main() {
	addr := flag.String("addr", ":9098", "listen address")
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(statusAt(time.Now()))
	})
	log.Printf("fakejson listening on %s", *addr)
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
