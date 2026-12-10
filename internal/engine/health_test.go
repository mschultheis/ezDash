package engine

import (
	"context"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func linkWithCheck(id string, c config.Check) config.Tile {
	return config.Tile{ID: id, Widget: "link", Interval: iv, Href: "http://x", Check: &c}
}

type healthMap map[string]discovery.HealthStatus

func (m healthMap) Get(k string) (discovery.HealthStatus, bool) { s, ok := m[k]; return s, ok }

func TestPlatformHealthStatus(t *testing.T) {
	tiles := []config.Tile{
		linkWithCheck("ok", config.Check{Docker: "web"}),
		linkWithCheck("warn", config.Check{Kubernetes: "media/jf"}),
		linkWithCheck("bad", config.Check{Docker: "db"}),
		linkWithCheck("off", config.Check{Docker: "x"}),
		linkWithCheck("gone", config.Check{Kubernetes: "media/none"}),
	}
	e, _ := newEngine(t, cfg(tiles...), map[string]source.Instant{})
	e.SetHealth(check.Health{
		Docker: healthMap{"docker:web": {Status: "ok", Detail: "docker: healthy"},
			"docker:db": {Status: "error", Detail: "docker: unhealthy"}},
		Kubernetes: healthMap{"k8s:media/jf": {Status: "warn", Detail: "kubernetes: 1/3 ready"}},
	})
	e.tick(context.Background(), iv)
	testutil.Eq(t, byID(t, e, "ok").Status, StatusOK)
	w := byID(t, e, "warn")
	testutil.Eq(t, w.Status, StatusWarn)
	testutil.Eq(t, w.Check.Detail, "kubernetes: 1/3 ready")
	testutil.Eq(t, w.Error, "")
	testutil.Eq(t, byID(t, e, "bad").Status, StatusError)
	testutil.Eq(t, byID(t, e, "gone").ErrorClass, source.ClassNotFound)

	// Docker is enabled above; a fresh engine without health reports the
	// disabled provider with class and hint.
	e2, _ := newEngine(t, cfg(linkWithCheck("off", config.Check{Docker: "x"})), map[string]source.Instant{})
	e2.SetHealth(check.Health{})
	e2.tick(context.Background(), iv)
	off := byID(t, e2, "off")
	testutil.Eq(t, off.Status, StatusError)
	testutil.Eq(t, off.Error, "docker discovery is not enabled")
	testutil.Eq(t, off.ErrorClass, source.ClassUnreachable)
	testutil.Eq(t, off.Hint, "set discovery.docker.enabled: true in ezdash.yaml")
}

func TestPlatformHealthPendingIsUnknown(t *testing.T) {
	e, _ := newEngine(t, cfg(linkWithCheck("p", config.Check{Docker: "web"})), map[string]source.Instant{})
	e.SetHealth(check.Health{Docker: discovery.NewHealthCache("docker", time.Now)})
	e.tick(context.Background(), iv)
	p := byID(t, e, "p")
	testutil.Eq(t, p.Status, StatusUnknown)
	testutil.Eq(t, p.Error, "")
}
