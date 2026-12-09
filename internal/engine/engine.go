// Package engine polls tile data from sources, deduplicates identical queries,
// evaluates thresholds and keeps the live state of every tile.
package engine

import (
	"context"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/metrics"
	"github.com/mschultheis/ezdash/internal/source"
)

// subBuffer is the event buffer per subscriber; a full buffer drops its oldest event.
const subBuffer = 64

// Engine holds the tile configuration, the sources and the live tile states.
// All fields below mu are protected by it.
type Engine struct {
	now func() time.Time
	// runCheck runs checks until SetHealth is called (tests replace it).
	runCheck func(context.Context, config.Check, time.Duration) check.Result
	health   atomic.Pointer[check.Health] // set by SetHealth

	mu       sync.Mutex
	sources  map[string]source.Instant
	tiles    map[string]config.Tile // by tile ID
	order    []string               // tile IDs in config order
	states   map[string]*TileState
	lastSent map[string]time.Time // when the last event per tile was sent
	errSeen  map[string]errSeen   // last logged error per tile
	subs     map[int]chan TileState
	nextSub  int
	changed  chan struct{} // closed by Apply to restart the Run loops
	history  History       // nil = no history

	rmu    sync.Mutex // protects rcache; never held while calling a source
	rcache map[rangeKey]rangeEntry
	rgen   int // bumped when rcache is dropped
}

// New creates an empty engine; now is the clock used for timestamps.
func New(now func() time.Time) *Engine {
	return &Engine{
		now:      now,
		runCheck: check.Run,
		sources:  map[string]source.Instant{},
		tiles:    map[string]config.Tile{},
		states:   map[string]*TileState{},
		lastSent: map[string]time.Time{},
		errSeen:  map[string]errSeen{},
		subs:     map[int]chan TileState{},
		changed:  make(chan struct{}),
	}
}

// SetHealth makes docker/kubernetes checks read h (the health caches of the
// enabled discovery providers). It may be called at any time; checks
// started afterwards use h.
func (e *Engine) SetHealth(h check.Health) { e.health.Store(&h) }

// check runs c with the health set by SetHealth, or runCheck before that.
func (e *Engine) check(ctx context.Context, c config.Check, timeout time.Duration) check.Result {
	if h := e.health.Load(); h != nil {
		return h.Run(ctx, c, timeout)
	}
	return e.runCheck(ctx, c, timeout)
}

// errSeen is the (class, message) of a tile's last logged error.
type errSeen struct{ class, msg string }

// Apply swaps sources and tiles. States of tiles whose ID still exists are
// kept, removed tiles drop their state, new tiles start as unknown. A running
// Run restarts its interval loops and polls immediately.
func (e *Engine) Apply(c *config.Config, sources map[string]source.Instant) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sources = sources
	names := make(map[string]bool, len(sources))
	for n := range sources {
		names[n] = true
	}
	metrics.RetainSources(names)
	e.dropRangeCache()
	e.tiles = map[string]config.Tile{}
	e.order = nil
	states := map[string]*TileState{}
	if c != nil {
		for _, p := range c.Pages {
			for _, g := range p.Groups {
				for _, t := range g.Tiles {
					if _, dup := e.tiles[t.ID]; dup {
						continue
					}
					e.tiles[t.ID] = t
					e.order = append(e.order, t.ID)
					states[t.ID] = rebase(e.states[t.ID], t)
				}
			}
		}
	}
	for id := range e.lastSent {
		if _, ok := states[id]; !ok {
			delete(e.lastSent, id)
		}
	}
	for id := range e.errSeen {
		if _, ok := states[id]; !ok {
			delete(e.errSeen, id)
		}
	}
	e.states = states
	close(e.changed)
	e.changed = make(chan struct{})
}

// rebase builds the state for tile t, keeping values of old by position.
func rebase(old *TileState, t config.Tile) *TileState {
	if t.Widget == "list" {
		return rebaseList(old, t)
	}
	s := &TileState{ID: t.ID, Status: StatusUnknown, Values: []ValueState{}}
	if old != nil {
		s.Updated, s.Stale, s.Error, s.Check, s.Message = old.Updated, old.Stale, old.Error, old.Check, old.Message
		s.ErrorClass, s.Hint, s.errSrc = old.ErrorClass, old.Hint, old.errSrc
	}
	for i, b := range bindings(t) {
		v := ValueState{Label: b.Label, Unit: b.Unit, Decimals: b.Decimals, Max: b.Max, bind: i}
		if old != nil && i < len(old.Values) {
			v.Value, v.Text = old.Values[i].Value, old.Values[i].Text
		}
		v.Status = valueStatus(b, v.Value)
		s.Values = append(s.Values, v)
	}
	s.Status = tileStatus(s)
	return s
}

// bindings returns the polled bindings of a tile: values for stat and list,
// series for timeseries (instant values for legend/current value), none
// otherwise.
func bindings(t config.Tile) []config.Binding {
	switch t.Widget {
	case "stat", "list":
		return t.Values
	case "timeseries":
		return t.Series
	}
	return nil
}

// Run polls until ctx is done: one loop per distinct tile interval, each
// polling immediately and then on every tick. Apply restarts the loops.
func (e *Engine) Run(ctx context.Context) {
	for {
		e.mu.Lock()
		changed := e.changed
		intervals := e.intervals()
		e.mu.Unlock()

		loopCtx, cancel := context.WithCancel(ctx)
		var wg sync.WaitGroup
		for _, iv := range intervals {
			wg.Add(1)
			go func(iv time.Duration) {
				defer wg.Done()
				e.loop(loopCtx, iv)
			}(iv)
		}
		select {
		case <-ctx.Done():
		case <-changed:
		}
		cancel()
		wg.Wait()
		if ctx.Err() != nil {
			return
		}
	}
}

func (e *Engine) loop(ctx context.Context, iv time.Duration) {
	t := time.NewTicker(iv)
	defer t.Stop()
	for {
		e.tick(ctx, iv)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// intervals returns the distinct intervals of all tiles that need polling.
// Caller holds mu.
func (e *Engine) intervals() []time.Duration {
	seen := map[time.Duration]bool{}
	var out []time.Duration
	for _, t := range e.tiles {
		if !polled(t) {
			continue
		}
		iv := interval(t)
		if !seen[iv] {
			seen[iv] = true
			out = append(out, iv)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func polled(t config.Tile) bool { return t.Check != nil || len(bindings(t)) > 0 }

// interval is the tile's poll interval; a missing one falls back to 30s.
func interval(t config.Tile) time.Duration {
	if t.Interval <= 0 {
		return 30 * time.Second
	}
	return t.Interval
}

// Snapshot returns copies of all tile states in config order.
func (e *Engine) Snapshot() []TileState {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]TileState, 0, len(e.order))
	for _, id := range e.order {
		out = append(out, e.states[id].clone())
	}
	return out
}

// Subscribe returns a channel of tile state changes and a cancel function
// (idempotent) that closes it. Sending never blocks: a full buffer loses its
// oldest event.
func (e *Engine) Subscribe() (<-chan TileState, func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	id := e.nextSub
	e.nextSub++
	ch := make(chan TileState, subBuffer)
	e.subs[id] = ch
	return ch, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if c, ok := e.subs[id]; ok {
			delete(e.subs, id)
			close(c)
		}
	}
}

// publish stores the new state and emits an event if it changed or the last
// event is older than the interval. Caller holds mu.
func (e *Engine) publish(s *TileState, iv time.Duration) {
	old := e.states[s.ID]
	e.states[s.ID] = s
	now := e.now()
	last, sent := e.lastSent[s.ID]
	if old != nil && sent && equalState(*old, *s) && now.Sub(last) <= iv {
		return
	}
	e.lastSent[s.ID] = now
	for _, ch := range e.subs {
		ev := s.clone()
		for {
			select {
			case ch <- ev:
			default:
				select { // full: drop the oldest event and retry
				case <-ch:
				default:
				}
				continue
			}
			break
		}
	}
}
