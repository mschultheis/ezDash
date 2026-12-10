package discovery

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
)

// Provider lists the discovered tiles of one platform (Docker, Kubernetes).
// Issues are objects that could not become a tile. A failed List returns an
// error; the manager keeps the provider's last good snapshot.
type Provider interface {
	Name() string
	List(ctx context.Context) ([]config.DiscoveredTile, []config.DiscoveryIssue, error)
}

// Hinter is implemented by provider errors that know how to fix the problem
// (e.g. "apply deploy/kubernetes/discovery-rbac.yaml"); the manager logs the
// hint next to the error.
type Hinter interface {
	Hint() string
}

// ErrorHint returns the hint of err if it (or an error it wraps) is a
// Hinter, else "".
func ErrorHint(err error) string {
	var h Hinter
	if errors.As(err, &h) {
		return h.Hint()
	}
	return ""
}

// ProviderStatus is what the Discovery panel shows for one provider.
type ProviderStatus struct {
	Name   string
	LastOK time.Time // zero until the first successful List
	Error  string    // last List error, empty after a success
	Hint   string    // how to fix Error, if the provider knows (Hinter)
	// Objects counts the objects that carried ezdash labels (tiles plus
	// skipped objects), Skipped those that could not become a tile.
	Objects, Tiles, Skipped int
	Issues                  []config.DiscoveryIssue
}

// Manager polls its providers and publishes the combined tile list when it
// changes.
type Manager struct {
	providers  []Provider // sorted by name
	interval   time.Duration
	staleAfter time.Duration
	now        func() time.Time
	publish    func([]config.DiscoveredTile)

	mu     sync.Mutex
	states map[string]*providerState
	last   []config.DiscoveredTile // last published list, never mutated
}

type providerState struct {
	lastOK time.Time
	err    string
	hint   string
	tiles  []config.DiscoveredTile // last good snapshot, sorted, owned by the manager
	issues []config.DiscoveryIssue
	logged map[config.DiscoveryIssue]bool
}

// NewManager returns a manager for providers. publish receives the combined
// list (providers in name order) whenever it changes; it must not modify it.
func NewManager(providers []Provider, interval, staleAfter time.Duration, now func() time.Time,
	publish func([]config.DiscoveredTile)) *Manager {
	ps := slices.Clone(providers)
	slices.SortStableFunc(ps, func(a, b Provider) int { return strings.Compare(a.Name(), b.Name()) })
	states := make(map[string]*providerState, len(ps))
	for _, p := range ps {
		states[p.Name()] = &providerState{logged: map[config.DiscoveryIssue]bool{}}
	}
	return &Manager{providers: ps, interval: interval, staleAfter: staleAfter, now: now,
		publish: publish, states: states, last: []config.DiscoveredTile{}}
}

// Run polls once at once, then every interval until ctx is done.
func (m *Manager) Run(ctx context.Context) {
	m.poll(ctx)
	t := time.NewTicker(m.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.poll(ctx)
		}
	}
}

// Status returns one entry per provider, in name order.
func (m *Manager) Status() []ProviderStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]ProviderStatus, 0, len(m.providers))
	for _, p := range m.providers {
		s := m.states[p.Name()]
		skipped := len(skippedRefs(s.issues))
		out = append(out, ProviderStatus{Name: p.Name(), LastOK: s.lastOK, Error: s.err, Hint: s.hint,
			Objects: len(s.tiles) + skipped, Tiles: len(s.tiles), Skipped: skipped,
			Issues: slices.Clone(s.issues)})
	}
	return out
}

// poll lists every provider once and publishes if the combined list changed.
func (m *Manager) poll(ctx context.Context) {
	for _, p := range m.providers {
		tiles, issues, err := p.List(ctx)
		m.record(p.Name(), tiles, issues, err)
	}
	m.mu.Lock()
	combined := m.combine()
	changed := !reflect.DeepEqual(combined, m.last)
	if changed {
		m.last = combined
	}
	m.mu.Unlock()
	if changed {
		m.publish(combined)
	}
}

// record stores one List result and logs what changed.
func (m *Manager) record(name string, tiles []config.DiscoveredTile, issues []config.DiscoveryIssue, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.states[name]
	if err != nil {
		hint := ErrorHint(err)
		if msg := err.Error(); msg != s.err {
			args := []any{"provider", name, "error", msg}
			if hint != "" {
				args = append(args, "hint", hint)
			}
			slog.Warn("discovery provider failed", args...)
		}
		s.err, s.hint = err.Error(), hint
		return
	}
	if s.err != "" {
		slog.Info("discovery provider recovered", "provider", name)
	}
	s.err, s.hint = "", ""
	s.lastOK = m.now()

	tiles = cloneTiles(tiles)
	slices.SortStableFunc(tiles, func(a, b config.DiscoveredTile) int {
		return strings.Compare(a.ID+"\x00"+a.Ref.String(), b.ID+"\x00"+b.Ref.String())
	})
	issues = slices.Clone(issues)
	if !reflect.DeepEqual(tiles, s.tiles) || !reflect.DeepEqual(issues, s.issues) {
		skipped := len(skippedRefs(issues))
		slog.Info("discovery", "provider", name, "objects", len(tiles)+skipped, "tiles", len(tiles), "skipped", skipped)
	}
	s.tiles, s.issues = tiles, issues

	// Warn once per issue; an issue that goes away and comes back is new.
	now := make(map[config.DiscoveryIssue]bool, len(issues))
	for _, is := range issues {
		now[is] = true
		if !s.logged[is] {
			slog.Warn("discovery skipped object", "provider", name, "object", is.Ref.String(),
				"key", is.Key, "error", is.Error)
		}
	}
	s.logged = now
}

// combine builds a fresh list: providers in name order, tiles marked stale
// for providers that have failed for longer than staleAfter. Caller holds mu.
func (m *Manager) combine() []config.DiscoveredTile {
	out := []config.DiscoveredTile{}
	now := m.now()
	for _, p := range m.providers {
		s := m.states[p.Name()]
		stale := s.err != "" && now.Sub(s.lastOK) > m.staleAfter
		for _, t := range s.tiles {
			t = cloneTile(t)
			t.Stale = t.Stale || stale
			out = append(out, t)
		}
	}
	return out
}

func skippedRefs(issues []config.DiscoveryIssue) map[config.ObjectRef]bool {
	refs := map[config.ObjectRef]bool{}
	for _, is := range issues {
		refs[is.Ref] = true
	}
	return refs
}

func cloneTiles(in []config.DiscoveredTile) []config.DiscoveredTile {
	out := make([]config.DiscoveredTile, len(in))
	for i, t := range in {
		out[i] = cloneTile(t)
	}
	return out
}

func cloneTile(t config.DiscoveredTile) config.DiscoveredTile {
	if t.Check != nil {
		c := *t.Check
		t.Check = &c
	}
	t.Params = maps.Clone(t.Params)
	return t
}
