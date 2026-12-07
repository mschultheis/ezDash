package server

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/engine"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/registry"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// The 502 body of the range endpoint must not reveal the source host or the
// query when the source is unreachable (real engine + prometheus client).
func TestRangeUnreachableHidesHostAndQuery(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	const q = `sum(rate(node_cpu_seconds_total{instance="secret-host"}[5m]))`
	cfg := &config.Config{
		Settings: config.Settings{Title: "Lab", Theme: "graphite", DefaultInterval: 30 * time.Second},
		Sources: map[string]config.SourceConfig{
			"vm": {Name: "vm", Type: "prometheus", URL: fmt.Sprintf("http://127.0.0.1:%d", port), Timeout: time.Second},
		},
		Pages: []config.Page{{Name: "Home", Groups: []config.Group{{Name: "Infra", Tiles: []config.Tile{
			{ID: "net", Title: "Net", Widget: "timeseries", Size: config.Size{W: 4, H: 2}, Range: time.Hour,
				Series: []config.Binding{{Label: "rx", Source: "vm", Query: q}}},
		}}}}},
	}
	src, err := registry.New(cfg.Sources["vm"], secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: "/nonexistent"})
	testutil.Require(t, err == nil, err)
	eng := engine.New(time.Now)
	eng.Apply(cfg, map[string]source.Instant{"vm": src})

	ts := newTestServer(t, eng, fakeStore{cfg: cfg}, testStatic)
	resp, body := get(t, ts.URL+"/api/tiles/net/range?range=1h")
	testutil.Eq(t, resp.StatusCode, 502)
	for _, bad := range []string{"127.0.0.1", fmt.Sprint(port), "node_cpu", "secret-host", "rate", "query"} {
		testutil.Require(t, !strings.Contains(body, bad), bad, " in ", body)
	}
	testutil.Require(t, strings.Contains(body, "connection refused"), body)
}
