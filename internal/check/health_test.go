package check

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

type fakeSource struct {
	m   map[string]discovery.HealthStatus
	err error
}

func (f fakeSource) Get(k string) (discovery.HealthStatus, bool) { s, ok := f.m[k]; return s, ok }
func (f fakeSource) Err() error                                  { return f.err }

func TestDashboardDockerCheckWithoutProvider(t *testing.T) {
	r := Run(context.Background(), config.Check{Docker: "zigbee2mqtt"}, time.Second)
	testutil.Require(t, !r.Up, r)
	testutil.Eq(t, r.Status, StatusError)
	testutil.Eq(t, r.Detail, "docker discovery is not enabled")
	testutil.Eq(t, r.Class, source.ClassUnreachable)
	testutil.Require(t, strings.Contains(r.Hint, "discovery.docker.enabled"), r.Hint)

	r = Health{Docker: fakeSource{}}.Run(context.Background(), config.Check{Kubernetes: "home/z2m"}, time.Second)
	testutil.Eq(t, r.Detail, "kubernetes discovery is not enabled")
	testutil.Eq(t, r.Class, source.ClassUnreachable)
	testutil.Require(t, strings.Contains(r.Hint, "discovery.kubernetes.enabled"), r.Hint)
}

func TestPlatformHealthCheck(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	h := Health{
		Docker: fakeSource{m: map[string]discovery.HealthStatus{
			"docker:db":  {Status: discovery.StatusError, Detail: "docker: unhealthy", Since: now.Add(-3*time.Minute - 10*time.Second)},
			"docker:web": {Status: discovery.StatusOK, Detail: "docker: healthy", Since: now.Add(-5 * time.Hour)},
			"docker:new": {Status: discovery.StatusWarn, Detail: "docker: starting", Since: now.Add(-5 * time.Second)},
		}},
		Kubernetes: fakeSource{m: map[string]discovery.HealthStatus{
			"k8s:media/jf": {Status: discovery.StatusWarn, Detail: "kubernetes: 1/3 ready", Since: now.Add(-50 * time.Hour)},
		}},
		Now: func() time.Time { return now },
	}
	ctx := context.Background()
	for _, tc := range []struct {
		c      config.Check
		up     bool
		status string
		detail string
	}{
		{config.Check{Docker: "db"}, false, StatusError, "docker: unhealthy (since 3 min)"},
		{config.Check{Docker: "web"}, true, StatusOK, "docker: healthy (since 5 h)"},
		{config.Check{Docker: "new"}, true, StatusWarn, "docker: starting (since <1 min)"},
		{config.Check{Kubernetes: "media/jf"}, true, StatusWarn, "kubernetes: 1/3 ready (since 2 d)"},
	} {
		r := h.Run(ctx, tc.c, time.Second)
		if r.Up != tc.up || r.Status != tc.status || r.Detail != tc.detail || r.Class != "" {
			t.Errorf("%+v: got %+v", tc.c, r)
		}
	}
	r := h.Run(ctx, config.Check{Docker: "x"}, time.Second)
	testutil.Require(t, !r.Up && r.Status == StatusError, r)
	testutil.Eq(t, r.Detail, `container "x" not found`)
	testutil.Eq(t, r.Class, source.ClassNotFound)
	r = h.Run(ctx, config.Check{Kubernetes: "ns/x"}, time.Second)
	testutil.Eq(t, r.Detail, "service ns/x not found")
	testutil.Eq(t, r.Class, source.ClassNotFound)
}

func TestPlatformHealthPendingAndFailed(t *testing.T) {
	ctx := context.Background()
	r := Health{Docker: fakeSource{err: discovery.ErrHealthPending}}.Run(ctx, config.Check{Docker: "x"}, time.Second)
	testutil.Eq(t, r.Status, StatusUnknown)
	testutil.Require(t, !r.Up && r.Class == "", r)

	r = Health{Docker: fakeSource{err: errors.New("dial unix /var/run/docker.sock: refused")}}.Run(ctx, config.Check{Docker: "x"}, time.Second)
	testutil.Eq(t, r.Status, StatusError)
	testutil.Eq(t, r.Detail, "docker: health unavailable")
	testutil.Eq(t, r.Class, source.ClassUnreachable)
}
