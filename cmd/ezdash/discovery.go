package main

import (
	"context"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
	"github.com/mschultheis/ezdash/internal/discovery/docker"
	"github.com/mschultheis/ezdash/internal/discovery/kubernetes"
)

// discoveryStore is the part of *config.Store the discovery runner needs.
type discoveryStore interface {
	Current() (*config.Config, error)
	SetDiscovered([]config.DiscoveredTile)
	Watching() <-chan struct{}
}

// platformProvider is a discovery provider that also reads platform health.
type platformProvider interface {
	discovery.Provider
	discovery.HealthProvider
}

// discoveryRunner runs one generation of discovery providers for the
// current discovery settings (spec §6): each provider is built once and
// shared by the Manager (tiles, every discovery.interval) and its
// HealthCache (docker/kubernetes checks). When the settings change on a
// reload, the old generation is stopped and a new one started.
type discoveryRunner struct {
	parent    context.Context
	log       *slog.Logger
	store     discoveryStore
	setHealth func(check.Health) // engine.SetHealth

	mu      sync.Mutex
	applied bool             // Sync ran with a valid config at least once
	set     config.Discovery // settings of the running generation (Allow cleared)
	cancel  context.CancelFunc
	mgr     *discovery.Manager         // nil: no provider could be built
	failed  []discovery.ProviderStatus // providers that could not be built
	done    chan struct{}              // closed when the running generation has stopped publishing
}

func newDiscoveryRunner(ctx context.Context, log *slog.Logger, st discoveryStore, setHealth func(check.Health)) *discoveryRunner {
	return &discoveryRunner{parent: ctx, log: log, store: st, setHealth: setHealth}
}

// providerSettings is d without the parts that only affect the merge
// (secrets.allow): changing those needs no new providers.
func providerSettings(d config.Discovery) config.Discovery {
	d.Allow = nil
	return d
}

func enabled(d config.Discovery) bool { return d.Docker.Enabled || d.Kubernetes.Enabled }

// Sync starts or restarts discovery for the store's current config. It
// does nothing while there is no valid config or when the provider
// settings did not change. Safe to call from Watch's onChange.
func (r *discoveryRunner) Sync() {
	c, _ := r.store.Current()
	if c == nil {
		return // degraded: keep what runs
	}
	next := providerSettings(c.Settings.Discovery)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.applied && (reflect.DeepEqual(next, r.set) || !enabled(next) && !enabled(r.set)) {
		r.set = next
		return
	}
	first := !r.applied
	r.applied, r.set = true, next
	if r.cancel != nil {
		r.cancel()
	}
	ctx, cancel := context.WithCancel(r.parent)
	r.cancel = cancel

	var providers []discovery.Provider
	h := check.Health{}
	r.failed = nil
	if next.Docker.Enabled {
		p, err := docker.New(next.Docker, next.HomepageCompat)
		h.Docker = r.start(ctx, config.ProviderDocker, p, err, next.Docker.HealthInterval, &providers)
	}
	if next.Kubernetes.Enabled {
		p, err := kubernetes.NewInCluster(next.Kubernetes, next.HomepageCompat)
		h.Kubernetes = r.start(ctx, config.ProviderKubernetes, p, err, next.Kubernetes.HealthInterval, &providers)
	}
	r.setHealth(h)

	r.mgr = nil
	if len(providers) > 0 {
		r.mgr = discovery.NewManager(providers, next.Interval, next.StaleAfter, time.Now, r.store.SetDiscovered)
	}
	prev, done, mgr := r.done, make(chan struct{}), r.mgr
	r.done = done
	go func() {
		defer close(done)
		// The previous generation must have stopped before its tiles are
		// cleared, or a late publish of it could bring them back.
		if prev != nil {
			<-prev
		}
		// Publishing before Watch has registered would never reach the
		// engine (config.Store.Watching).
		select {
		case <-r.store.Watching():
		case <-ctx.Done():
			return
		}
		if !first && ctx.Err() == nil {
			r.store.SetDiscovered(nil) // the new providers publish their own tiles
		}
		if mgr != nil && ctx.Err() == nil {
			mgr.Run(ctx)
		}
	}()
}

// start returns the health source of one provider: a running HealthCache,
// or, if the provider could not be built, a source that reports the error.
// A built provider is added to providers.
func (r *discoveryRunner) start(ctx context.Context, name string, p platformProvider, err error,
	every time.Duration, providers *[]discovery.Provider) check.HealthSource {
	if err != nil {
		args := []any{"provider", name, "error", err.Error()}
		hint := discovery.ErrorHint(err)
		if hint != "" {
			args = append(args, "hint", hint)
		}
		r.log.Warn("discovery provider unavailable", args...)
		r.failed = append(r.failed, discovery.ProviderStatus{Name: name, Error: err.Error(), Hint: hint,
			Issues: []config.DiscoveryIssue{}})
		return failedHealth{err}
	}
	*providers = append(*providers, p)
	hc := discovery.NewHealthCache(name, time.Now)
	go hc.Run(ctx, p, every)
	r.log.Info("discovery enabled", "provider", name, "health_interval", every.String())
	return hc
}

// Status is one entry per enabled provider, in name order (Discovery
// panel).
func (r *discoveryRunner) Status() []discovery.ProviderStatus {
	r.mu.Lock()
	mgr, failed := r.mgr, slices.Clone(r.failed)
	r.mu.Unlock()
	var out []discovery.ProviderStatus
	if mgr != nil {
		out = mgr.Status()
	}
	out = append(out, failed...)
	slices.SortStableFunc(out, func(a, b discovery.ProviderStatus) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// failedHealth answers every key with the build error of its provider, so
// its checks report "health unavailable" instead of "not enabled".
type failedHealth struct{ err error }

func (failedHealth) Get(string) (discovery.HealthStatus, bool) {
	return discovery.HealthStatus{}, false
}
func (f failedHealth) Err() error { return f.err }
