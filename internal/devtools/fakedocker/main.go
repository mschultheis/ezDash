// Command fakedocker is a development-only fake Docker Engine API for the
// docker discovery provider. GET /containers/json answers three containers
// with ezdash labels: a healthy one, an unhealthy one and one with a
// malformed label (skipped by discovery), so discovery, platform health and
// the editor's Discovery panel can be developed without Docker (see
// `just dev` and examples/dev).
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"time"
)

type container struct {
	ID     string            `json:"Id"`
	Names  []string          `json:"Names"`
	State  string            `json:"State"`
	Status string            `json:"Status"`
	Labels map[string]string `json:"Labels"`
}

func containers() []container {
	return []container{
		{ID: "a1", Names: []string{"/whoami"}, State: "running", Status: "Up 2 hours (healthy)",
			Labels: map[string]string{"ezdash.enable": "true", "ezdash.title": "Whoami",
				"ezdash.href": "https://whoami.home.example", "ezdash.description": "Echo service (fake Docker)"}},
		{ID: "b2", Names: []string{"/zigbee2mqtt"}, State: "running", Status: "Up 5 minutes (unhealthy)",
			Labels: map[string]string{"ezdash.enable": "true", "ezdash.title": "Zigbee2MQTT",
				"ezdash.icon": "zigbee2mqtt", "ezdash.href": "https://z2m.home.example"}},
		{ID: "c3", Names: []string{"/broken"}, State: "running", Status: "Up 1 hour",
			Labels: map[string]string{"ezdash.enable": "true", "ezdash.order": "first"}},
	}
}

func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /containers/json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(containers())
	})
	return mux
}

func main() {
	addr := flag.String("addr", "127.0.0.1:9094", "listen address")
	flag.Parse()
	log.Printf("fakedocker listening on %s", *addr)
	srv := &http.Server{Addr: *addr, Handler: handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
