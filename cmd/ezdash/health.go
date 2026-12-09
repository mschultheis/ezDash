package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
	"github.com/mschultheis/ezdash/internal/discovery/docker"
	"github.com/mschultheis/ezdash/internal/discovery/kubernetes"
)

// startHealth starts one health cache per enabled discovery provider (spec
// §6.6) and returns what docker/kubernetes checks read. The providers are
// built from the startup config, so changing discovery.docker or
// discovery.kubernetes needs a restart.
//
// Seam for the discovery wiring: build the providers once and hand the same
// instances to the discovery Manager and to these caches.
func startHealth(ctx context.Context, log *slog.Logger, c *config.Config) check.Health {
	var h check.Health
	if c == nil {
		return h
	}
	d := c.Settings.Discovery
	if d.Docker.Enabled {
		p, err := docker.New(d.Docker, d.HomepageCompat)
		h.Docker = runHealth(ctx, log, config.ProviderDocker, provider(p, err), d.Docker.HealthInterval)
	}
	if d.Kubernetes.Enabled {
		p, err := kubernetes.NewInCluster(d.Kubernetes, d.HomepageCompat)
		h.Kubernetes = runHealth(ctx, log, config.ProviderKubernetes, provider(p, err), d.Kubernetes.HealthInterval)
	}
	return h
}

// provider returns p, or a provider that always fails with err, so a
// provider that cannot be built reports "health unavailable" instead of
// "not enabled".
func provider[P discovery.HealthProvider](p P, err error) discovery.HealthProvider {
	if err != nil {
		return failedHealth{err}
	}
	return p
}

type failedHealth struct{ err error }

func (f failedHealth) Health(context.Context) (map[string]discovery.HealthStatus, error) {
	return nil, f.err
}

func runHealth(ctx context.Context, log *slog.Logger, name string, p discovery.HealthProvider, every time.Duration) *discovery.HealthCache {
	hc := discovery.NewHealthCache(name, time.Now)
	go hc.Run(ctx, p, every)
	log.Info("platform health enabled", "provider", name, "interval", every.String())
	return hc
}
