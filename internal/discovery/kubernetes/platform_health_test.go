package kubernetes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// sliceOf is an EndpointSlice of Service ns/svc with ready flags per pod.
func sliceOf(ns, svc string, ready ...bool) map[string]any {
	var eps []map[string]any
	for i, r := range ready {
		eps = append(eps, map[string]any{
			"addresses":  []string{"192.0.2." + string(rune('1'+i))},
			"conditions": map[string]any{"ready": r},
			"targetRef":  map[string]any{"kind": "Pod", "namespace": ns, "name": svc + "-" + string(rune('a'+i))},
		})
	}
	return map[string]any{
		"metadata":  map[string]any{"namespace": ns, "labels": map[string]string{"kubernetes.io/service-name": svc}},
		"endpoints": eps,
	}
}

type healthFunc func(context.Context) (map[string]discovery.HealthStatus, error)

func (f healthFunc) Health(ctx context.Context) (map[string]discovery.HealthStatus, error) {
	return f(ctx)
}

// TestDiscoveredLinkTileUsesKubernetesHealth: a discovered cockpit tile
// behind a Service whose EndpointSlice has 1 of 2 endpoints ready shows warn
// from the readiness data, without any request to the service (spec 6.6).
func TestDiscoveredLinkTileUsesKubernetesHealth(t *testing.T) {
	var hits atomic.Int64
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.Error(w, "must not be called", http.StatusTeapot)
	}))
	t.Cleanup(svc.Close)

	raw, err := json.Marshal([]any{
		sliceOf("tools", "cockpit", true, false),
		sliceOf("tools", "dozzle", true, true),
		sliceOf("tools", "zigbee2mqtt", false, false),
	})
	testutil.Require(t, err == nil, err)
	var slices []endpointSlice
	testutil.Require(t, json.Unmarshal(raw, &slices) == nil)
	got := sliceHealth(slices)

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	cache := discovery.NewHealthCache("kubernetes", func() time.Time { return now })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go cache.Run(ctx, healthFunc(func(context.Context) (map[string]discovery.HealthStatus, error) { return got, nil }), time.Hour)
	for deadline := time.Now().Add(5 * time.Second); cache.Err() != nil; time.Sleep(time.Millisecond) {
		testutil.Require(t, time.Now().Before(deadline), "health poll did not finish")
	}
	h := check.Health{Kubernetes: cache, Now: func() time.Time { return now }}

	dir := t.TempDir()
	for name, content := range map[string]string{
		"ezdash.yaml":    "title: Test\n",
		"sources.yaml":   "sources: {}\n",
		"dashboard.yaml": "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n          - { id: x, title: X, widget: link, href: \"https://x.home.example\" }\n",
	} {
		testutil.Require(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600) == nil)
	}
	r := secrets.FromEnv()
	base, err := config.LoadWith(dir, r)
	testutil.Require(t, err == nil, err)

	for _, tc := range []struct {
		tpl, status, detail string
		up                  bool
	}{
		{"cockpit", check.StatusWarn, "kubernetes: 1/2 ready (since <1 min)", true},
		{"dozzle", check.StatusOK, "kubernetes: 2/2 ready (since <1 min)", true},
		{"zigbee2mqtt", check.StatusError, "kubernetes: 0/2 ready (since <1 min)", false},
	} {
		t.Run(tc.tpl, func(t *testing.T) {
			d := config.DiscoveredTile{Ref: config.ObjectRef{Provider: config.ProviderKubernetes, Kind: "service", Namespace: "tools", Name: tc.tpl},
				ID: "k8s.service.tools." + tc.tpl, Title: tc.tpl, Template: tc.tpl,
				Params: map[string]string{"url": svc.URL}, HealthRef: "k8s:tools/" + tc.tpl}
			c, st := config.MergeDiscovered(base, dir, r, []config.DiscoveredTile{d})
			testutil.Eq(t, st[0].State, config.DiscoveredStateTile)
			var tile *config.Tile
			for pi := range c.Pages {
				for gi := range c.Pages[pi].Groups {
					for ti := range c.Pages[pi].Groups[gi].Tiles {
						if tl := &c.Pages[pi].Groups[gi].Tiles[ti]; tl.ID == d.ID {
							tile = tl
						}
					}
				}
			}
			testutil.Require(t, tile != nil, "tile missing")
			testutil.Eq(t, tile.Check, &config.Check{Kubernetes: "tools/" + tc.tpl})
			res := h.Run(context.Background(), *tile.Check, time.Second)
			testutil.Eq(t, res.Status, tc.status)
			testutil.Eq(t, res.Detail, tc.detail)
			testutil.Eq(t, res.Up, tc.up)
		})
	}
	testutil.Eq(t, hits.Load(), int64(0))
}
