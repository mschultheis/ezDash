package discovery

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Health status values (the tile status they map to).
const (
	StatusOK    = "ok"
	StatusWarn  = "warn"
	StatusError = "error"
)

// HealthStatus is the platform health of one container or Service (spec
// §6.6). Detail names the source, e.g. "docker: unhealthy" or
// "kubernetes: 1/3 ready"; Since is when Status last changed (set by the
// HealthCache).
type HealthStatus struct {
	Status string // ok | warn | error
	Detail string
	Since  time.Time
}

// HealthProvider reads the health of every object of one platform, keyed
// docker:<container name> or k8s:<namespace>/<service>.
type HealthProvider interface {
	Health(ctx context.Context) (map[string]HealthStatus, error)
}

// ErrHealthPending is HealthCache.Err before the first poll has finished.
var ErrHealthPending = errors.New("health not polled yet")

// HealthCache polls a HealthProvider on its own interval and serves the
// last answer. A failed poll drops the snapshot: stale health is worse than
// none.
type HealthCache struct {
	name string // provider name for logs
	now  func() time.Time

	mu     sync.Mutex
	status map[string]HealthStatus
	err    error
}

// NewHealthCache returns an empty cache; name (docker, kubernetes) labels
// its log lines, now is the clock for Since.
func NewHealthCache(name string, now func() time.Time) *HealthCache {
	return &HealthCache{name: name, now: now, err: ErrHealthPending}
}

// Run polls p immediately and then every interval until ctx is done.
func (h *HealthCache) Run(ctx context.Context, p HealthProvider, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		h.poll(ctx, p)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// poll reads p once and stores the result. Since is kept for keys whose
// status did not change.
func (h *HealthCache) poll(ctx context.Context, p HealthProvider) {
	got, err := p.Health(ctx)
	if ctx.Err() != nil {
		return // shutdown: keep the state, nobody reads it any more
	}
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if err != nil {
		if h.err == nil || h.err.Error() != err.Error() {
			args := []any{"provider", h.name, "err", err}
			var hi Hinter
			if errors.As(err, &hi) && hi.Hint() != "" {
				args = append(args, "hint", hi.Hint())
			}
			slog.Warn("health poll failed", args...)
		}
		h.status, h.err = nil, err
		return
	}
	if h.err != nil && !errors.Is(h.err, ErrHealthPending) {
		slog.Info("health poll recovered", "provider", h.name)
	}
	next := make(map[string]HealthStatus, len(got))
	for k, s := range got {
		if old, ok := h.status[k]; ok && old.Status == s.Status {
			s.Since = old.Since
		} else {
			s.Since = now
		}
		next[k] = s
	}
	h.status, h.err = next, nil
}

// Get returns the health of key; false if the key is unknown or the last
// poll failed (see Err).
func (h *HealthCache) Get(key string) (HealthStatus, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s, ok := h.status[key]
	return s, ok
}

// Err is nil after a successful poll, ErrHealthPending before the first one
// and the poll error after a failed one.
func (h *HealthCache) Err() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.err
}

// ParseDockerStatus maps a container's State and Status text from
// /containers/json to a health status: healthy → ok, health: starting →
// warn, unhealthy → error, running without healthcheck → ok,
// created/restarting → warn, exited/dead/paused → error. Engines that do not
// send State are judged by the Status text alone.
func ParseDockerStatus(state, status string) HealthStatus {
	state = strings.ToLower(state)
	low := strings.ToLower(status)
	if state == "" {
		switch {
		case strings.HasPrefix(low, "up"):
			state = "running"
			if strings.Contains(low, "(paused)") {
				state = "paused"
			}
		case strings.HasPrefix(low, "exited"):
			state = "exited"
		case strings.HasPrefix(low, "restarting"):
			state = "restarting"
		case strings.HasPrefix(low, "created"):
			state = "created"
		case strings.HasPrefix(low, "dead"):
			state = "dead"
		case strings.HasPrefix(low, "removal"):
			state = "removing"
		default:
			state = "unknown"
		}
	}
	switch state {
	case "running":
		switch {
		case strings.Contains(low, "(unhealthy)"):
			return HealthStatus{Status: StatusError, Detail: "docker: unhealthy"}
		case strings.Contains(low, "(health: starting)"):
			return HealthStatus{Status: StatusWarn, Detail: "docker: starting"}
		case strings.Contains(low, "(healthy)"):
			return HealthStatus{Status: StatusOK, Detail: "docker: healthy"}
		}
		return HealthStatus{Status: StatusOK, Detail: "docker: running"}
	case "exited", "dead", "paused":
		return HealthStatus{Status: StatusError, Detail: "docker: " + state}
	}
	// created, restarting, removing and states newer engines may add.
	return HealthStatus{Status: StatusWarn, Detail: "docker: " + safeState(state)}
}

// safeState echoes a state only if it is a short lowercase word.
func safeState(s string) string {
	if len(s) > 20 || strings.Trim(s, "abcdefghijklmnopqrstuvwxyz") != "" {
		return "unknown"
	}
	return s
}
