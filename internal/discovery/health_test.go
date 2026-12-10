package discovery

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestParseDockerStatus(t *testing.T) {
	for _, tc := range []struct {
		state, status, want, detail string
	}{
		{"running", "Up 3 hours (healthy)", StatusOK, "docker: healthy"},
		{"running", "Up 5 seconds (health: starting)", StatusWarn, "docker: starting"},
		{"running", "Up 2 hours (unhealthy)", StatusError, "docker: unhealthy"},
		{"running", "Up 1 minute", StatusOK, "docker: running"},
		{"exited", "Exited (0) 1 hour ago", StatusError, "docker: exited"},
		{"dead", "Dead", StatusError, "docker: dead"},
		{"paused", "Up 2 hours (Paused)", StatusError, "docker: paused"},
		{"restarting", "Restarting (1) 3 seconds ago", StatusWarn, "docker: restarting"},
		{"created", "Created", StatusWarn, "docker: created"},
		{"removing", "Removal In Progress", StatusWarn, "docker: removing"},
		// Old engines without State: the status text decides.
		{"", "Up 3 hours (healthy)", StatusOK, "docker: healthy"},
		{"", "Exited (137) 2 days ago", StatusError, "docker: exited"},
	} {
		got := ParseDockerStatus(tc.state, tc.status)
		if got.Status != tc.want || got.Detail != tc.detail {
			t.Errorf("ParseDockerStatus(%q, %q) = %+v, want %s %q", tc.state, tc.status, got, tc.want, tc.detail)
		}
	}
}

type fakeHealth struct {
	mu  sync.Mutex
	res []map[string]HealthStatus
	err []error
	n   int
}

func (f *fakeHealth) Health(context.Context) (map[string]HealthStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := min(f.n, len(f.res)-1)
	f.n++
	return f.res[i], f.err[i]
}

func TestHealthCacheSince(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	h := NewHealthCache("docker", func() time.Time { return now })
	if _, ok := h.Get("docker:a"); ok {
		t.Fatal("value before the first poll")
	}
	if !errors.Is(h.Err(), ErrHealthPending) {
		t.Fatalf("Err before poll = %v", h.Err())
	}
	p := &fakeHealth{
		res: []map[string]HealthStatus{
			{"docker:a": {Status: StatusOK, Detail: "docker: healthy"}},
			{"docker:a": {Status: StatusOK, Detail: "docker: healthy"}},
			{"docker:a": {Status: StatusError, Detail: "docker: unhealthy"}},
			nil,
		},
		err: []error{nil, nil, nil, errors.New("boom")},
	}
	start := now
	h.poll(context.Background(), p)
	if s, ok := h.Get("docker:a"); !ok || s.Status != StatusOK || !s.Since.Equal(start) || h.Err() != nil {
		t.Fatalf("first = %+v %v %v", s, ok, h.Err())
	}
	now = now.Add(time.Minute)
	h.poll(context.Background(), p)
	if s, _ := h.Get("docker:a"); !s.Since.Equal(start) {
		t.Errorf("unchanged status moved since: %+v", s)
	}
	now = now.Add(time.Minute)
	h.poll(context.Background(), p)
	if s, _ := h.Get("docker:a"); s.Status != StatusError || !s.Since.Equal(now) {
		t.Errorf("changed status: %+v", s)
	}
	h.poll(context.Background(), p)
	if _, ok := h.Get("docker:a"); ok {
		t.Error("stale value served after a failed poll")
	}
	if h.Err() == nil || errors.Is(h.Err(), ErrHealthPending) {
		t.Errorf("Err after failure = %v", h.Err())
	}
}

func TestHealthCacheRunStopsWithContext(t *testing.T) {
	h := NewHealthCache("docker", time.Now)
	p := &fakeHealth{res: []map[string]HealthStatus{{"docker:a": {Status: StatusOK}}}, err: []error{nil}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.Run(ctx, p, time.Hour); close(done) }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, ok := h.Get("docker:a"); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("first poll did not run immediately")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}
