package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
)

// fakeDiscoveryStore records SetDiscovered calls.
type fakeDiscoveryStore struct {
	mu       sync.Mutex
	cfg      *config.Config
	got      [][]config.DiscoveredTile
	watching chan struct{}
}

func newFakeDiscoveryStore(c *config.Config) *fakeDiscoveryStore {
	w := make(chan struct{})
	close(w)
	return &fakeDiscoveryStore{cfg: c, watching: w}
}

func (f *fakeDiscoveryStore) Current() (*config.Config, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cfg, nil
}

func (f *fakeDiscoveryStore) set(c *config.Config) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cfg = c
}

func (f *fakeDiscoveryStore) SetDiscovered(items []config.DiscoveredTile) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, items)
}

func (f *fakeDiscoveryStore) Watching() <-chan struct{} { return f.watching }

func (f *fakeDiscoveryStore) last() (int, []config.DiscoveredTile) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.got) == 0 {
		return 0, nil
	}
	return len(f.got), f.got[len(f.got)-1]
}

// healthBox records the latest SetHealth.
type healthBox struct {
	mu sync.Mutex
	h  check.Health
	n  int
}

func (b *healthBox) set(h check.Health) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.h, b.n = h, b.n+1
}

func (b *healthBox) get() (check.Health, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.h, b.n
}

func fakeDockerAPI(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[{"Names":["/z2m"],"State":"running","Status":"Up 1 hour (unhealthy)",`+
			`"Labels":{"ezdash.enable":"true","ezdash.title":"Zigbee","ezdash.href":"https://z2m.home.example"}}]`)
	}))
	t.Cleanup(srv.Close)
	return "tcp://" + strings.TrimPrefix(srv.URL, "http://")
}

func dockerConfig(endpoint string) *config.Config {
	c := &config.Config{}
	c.Settings.Discovery = config.Discovery{Interval: time.Hour, StaleAfter: time.Hour,
		Docker: config.DockerDiscovery{Enabled: true, Endpoint: endpoint, HealthInterval: time.Hour}}
	return c
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timeout waiting for " + what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestDiscoveryRunnerDocker(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := newFakeDiscoveryStore(dockerConfig(fakeDockerAPI(t)))
	var hb healthBox
	r := newDiscoveryRunner(ctx, quietLog(), st, hb.set)
	r.Sync()

	waitFor(t, "discovered tiles", func() bool { n, _ := st.last(); return n > 0 })
	_, items := st.last()
	if len(items) != 1 || items[0].ID != "docker.z2m" || items[0].Title != "Zigbee" {
		t.Fatalf("items = %+v", items)
	}
	h, _ := hb.get()
	waitFor(t, "docker health", func() bool {
		res := h.Run(ctx, config.Check{Docker: "z2m"}, time.Second)
		return res.Status == check.StatusError && strings.HasPrefix(res.Detail, "docker: unhealthy")
	})
	if res := h.Run(ctx, config.Check{Kubernetes: "a/b"}, time.Second); res.Detail != "kubernetes discovery is not enabled" {
		t.Errorf("kubernetes = %+v", res)
	}
	waitFor(t, "provider status", func() bool {
		s := r.Status()
		return len(s) == 1 && s[0].Name == "docker" && s[0].Tiles == 1 && !s[0].LastOK.IsZero()
	})

	// A reload with the same discovery settings keeps the generation.
	_, n := hb.get()
	r.Sync()
	if _, n2 := hb.get(); n2 != n {
		t.Errorf("unchanged settings restarted discovery (%d -> %d)", n, n2)
	}

	// Disabling discovery clears the tiles and the health.
	st.set(&config.Config{})
	r.Sync()
	waitFor(t, "cleared tiles", func() bool { n, items := st.last(); return n > 1 && len(items) == 0 })
	h, _ = hb.get()
	if res := h.Run(ctx, config.Check{Docker: "z2m"}, time.Second); res.Detail != "docker discovery is not enabled" {
		t.Errorf("after disable = %+v", res)
	}
	if s := r.Status(); len(s) != 0 {
		t.Errorf("status after disable = %+v", s)
	}
}

func TestDiscoveryRunnerBuildError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c := &config.Config{}
	c.Settings.Discovery = config.Discovery{Interval: time.Hour, StaleAfter: time.Hour,
		Kubernetes: config.KubeDiscovery{Enabled: true, HealthInterval: time.Hour}}
	st := newFakeDiscoveryStore(c)
	var hb healthBox
	var logs strings.Builder
	var lmu sync.Mutex
	log := slog.New(slog.NewTextHandler(lockedWriter{&lmu, &logs}, nil))
	r := newDiscoveryRunner(ctx, log, st, hb.set)
	r.Sync() // not running in a cluster: no panic

	s := r.Status()
	if len(s) != 1 || s[0].Name != "kubernetes" || !strings.Contains(s[0].Error, "not running in a cluster") ||
		!strings.Contains(s[0].Hint, "disable discovery.kubernetes") {
		t.Fatalf("status = %+v", s)
	}
	h, _ := hb.get()
	if res := h.Run(ctx, config.Check{Kubernetes: "media/jellyfin"}, time.Second); res.Detail != "kubernetes: health unavailable" {
		t.Errorf("health = %+v", res)
	}
	r.Sync() // unchanged: logged once
	lmu.Lock()
	out := logs.String()
	lmu.Unlock()
	if strings.Count(out, "discovery provider unavailable") != 1 || !strings.Contains(out, "hint=") {
		t.Errorf("log = %q", out)
	}
	if n, _ := st.last(); n != 0 {
		t.Errorf("published %d times without a provider", n)
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
