package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

const iv = 30 * time.Second

// fakeSource counts calls per query and returns configured values or an error.
type fakeSource struct {
	mu    sync.Mutex
	calls map[string]int
	vals  map[string][]float64
	err   error
}

func newFake() *fakeSource {
	return &fakeSource{calls: map[string]int{}, vals: map[string][]float64{}}
}

func (f *fakeSource) set(q string, vs ...float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.vals[q] = vs
}

func (f *fakeSource) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func (f *fakeSource) count(q string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[q]
}

func (f *fakeSource) Instant(_ context.Context, q string) ([]source.Sample, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[q]++
	if f.err != nil {
		return nil, f.err
	}
	out := []source.Sample{}
	for _, v := range f.vals[q] {
		v := v
		out = append(out, source.Sample{Labels: map[string]string{}, Value: &v})
	}
	return out, nil
}

// fakeClock is a manually advanced clock.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func f64(v float64) *float64 { return &v }

func stat(id, src, q string) config.Tile {
	return config.Tile{ID: id, Widget: "stat", Interval: iv,
		Values: []config.Binding{{Label: id, Source: src, Query: q}}}
}

func cfg(tiles ...config.Tile) *config.Config {
	return &config.Config{Pages: []config.Page{{Name: "p", Groups: []config.Group{{Name: "g", Tiles: tiles}}}}}
}

func newEngine(t *testing.T, c *config.Config, srcs map[string]source.Instant) (*Engine, *fakeClock) {
	t.Helper()
	clk := &fakeClock{t: time.Unix(1_700_000_000, 0)}
	e := New(clk.now)
	e.runCheck = func(context.Context, config.Check, time.Duration) check.Result {
		return check.Result{Up: true}
	}
	e.Apply(c, srcs)
	return e, clk
}

func byID(t *testing.T, e *Engine, id string) TileState {
	t.Helper()
	for _, s := range e.Snapshot() {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("tile %q not in snapshot", id)
	return TileState{}
}

func TestDedupSameQuery(t *testing.T) {
	src := newFake()
	src.set("up", 1)
	e, _ := newEngine(t, cfg(stat("a", "prom", "up"), stat("b", "prom", "up")),
		map[string]source.Instant{"prom": src})
	e.tick(context.Background(), iv)
	testutil.Eq(t, src.count("up"), 1)
	e.tick(context.Background(), iv)
	testutil.Eq(t, src.count("up"), 2)
	testutil.Eq(t, *byID(t, e, "a").Values[0].Value, 1.0)
	testutil.Eq(t, *byID(t, e, "b").Values[0].Value, 1.0)
}

func TestThresholds(t *testing.T) {
	src := newFake()
	hi := stat("hi", "prom", "cpu")
	hi.Values[0].Warn, hi.Values[0].Crit = f64(80), f64(95)
	lo := stat("lo", "prom", "free")
	lo.Values[0].Warn, lo.Values[0].Crit, lo.Values[0].Below = f64(20), f64(5), true
	e, _ := newEngine(t, cfg(hi, lo), map[string]source.Instant{"prom": src})

	src.set("cpu", 85)
	src.set("free", 10)
	e.tick(context.Background(), iv)
	testutil.Eq(t, byID(t, e, "hi").Values[0].Status, "warn")
	testutil.Eq(t, byID(t, e, "hi").Status, "warn")
	testutil.Eq(t, byID(t, e, "lo").Values[0].Status, "warn")
	testutil.Eq(t, byID(t, e, "lo").Status, "warn")

	src.set("cpu", 96)
	src.set("free", 50)
	e.tick(context.Background(), iv)
	testutil.Eq(t, byID(t, e, "hi").Values[0].Status, "error")
	testutil.Eq(t, byID(t, e, "hi").Status, "error")
	testutil.Eq(t, byID(t, e, "lo").Status, "ok")

	src.set("cpu", 10)
	src.set("free", 2)
	e.tick(context.Background(), iv)
	testutil.Eq(t, byID(t, e, "hi").Status, "ok")
	testutil.Eq(t, byID(t, e, "lo").Status, "error")
}

func TestSourceDownKeepsStale(t *testing.T) {
	down, other := newFake(), newFake()
	down.set("q", 5)
	other.set("q2", 7)
	e, clk := newEngine(t, cfg(stat("a", "down", "q"), stat("b", "other", "q2")),
		map[string]source.Instant{"down": down, "other": other})
	e.tick(context.Background(), iv)
	a := byID(t, e, "a")
	testutil.Eq(t, a.Status, "ok")
	testutil.Eq(t, a.Stale, false)
	firstB := byID(t, e, "b").Updated

	clk.advance(iv)
	down.fail(errors.New("connection refused"))
	other.set("q2", 8)
	e.tick(context.Background(), iv)
	a = byID(t, e, "a")
	testutil.Eq(t, *a.Values[0].Value, 5.0)
	testutil.Eq(t, a.Stale, true)
	testutil.Eq(t, a.Status, "error")
	testutil.Require(t, a.Error != "", "error message expected")
	b := byID(t, e, "b")
	testutil.Eq(t, b.Status, "ok")
	testutil.Eq(t, b.Stale, false)
	testutil.Eq(t, *b.Values[0].Value, 8.0)
	testutil.Require(t, b.Updated > firstB, "other tile must keep updating")

	clk.advance(iv)
	down.fail(nil)
	down.set("q", 6)
	e.tick(context.Background(), iv)
	a = byID(t, e, "a")
	testutil.Eq(t, a.Stale, false)
	testutil.Eq(t, a.Status, "ok")
	testutil.Eq(t, a.Error, "")
	testutil.Eq(t, *a.Values[0].Value, 6.0)
}

func TestSourceTimeoutKeepsStale(t *testing.T) {
	ok := newFake()
	ok.set("q", 1)
	slow, fast := stat("slow", "hang", "q"), stat("fast", "ok", "q")
	slow.Interval, fast.Interval = 50*time.Millisecond, 50*time.Millisecond
	e, _ := newEngine(t, cfg(slow, fast),
		map[string]source.Instant{"hang": hangSource{}, "ok": ok})
	e.tick(context.Background(), 50*time.Millisecond)
	testutil.Eq(t, byID(t, e, "slow").Status, "error")
	testutil.Eq(t, byID(t, e, "slow").Stale, true)
	testutil.Eq(t, byID(t, e, "fast").Status, "ok")
}

// hangSource blocks until the context is done.
type hangSource struct{}

func (hangSource) Instant(ctx context.Context, _ string) ([]source.Sample, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestMultiSeriesStat(t *testing.T) {
	src := newFake()
	src.set("q", 1, 2)
	e, _ := newEngine(t, cfg(stat("a", "prom", "q")), map[string]source.Instant{"prom": src})
	e.tick(context.Background(), iv)
	a := byID(t, e, "a")
	testutil.Require(t, a.Values[0].Value == nil, "value must be nil")
	testutil.Eq(t, a.Error, "query returned 2 series, expected 1")
	testutil.Eq(t, a.Status, "error")
}

func TestEmptyStat(t *testing.T) {
	src := newFake()
	e, _ := newEngine(t, cfg(stat("a", "prom", "q")), map[string]source.Instant{"prom": src})
	e.tick(context.Background(), iv)
	a := byID(t, e, "a")
	testutil.Require(t, a.Values[0].Value == nil, "value must be nil")
	testutil.Eq(t, a.Error, "")
	testutil.Eq(t, a.Status, "unknown")
	testutil.Eq(t, a.Values[0].Status, "unknown")
	b, err := json.Marshal(a)
	testutil.Eq(t, err, nil)
	testutil.Require(t, json.Valid(b), "valid json")
}

func TestCheckDown(t *testing.T) {
	src := newFake()
	src.set("q", 1)
	tile := stat("a", "prom", "q")
	tile.Check = &config.Check{TCP: "host:1"}
	e, _ := newEngine(t, cfg(tile), map[string]source.Instant{"prom": src})
	var gotTimeout time.Duration
	e.runCheck = func(_ context.Context, _ config.Check, to time.Duration) check.Result {
		gotTimeout = to
		return check.Result{Up: false, Detail: "connection refused"}
	}
	e.tick(context.Background(), iv)
	a := byID(t, e, "a")
	testutil.Eq(t, a.Values[0].Status, "ok")
	testutil.Eq(t, a.Status, "error")
	testutil.Eq(t, a.Check.Up, false)
	testutil.Eq(t, gotTimeout, 10*time.Second)
}

func TestStatusAndLinkTiles(t *testing.T) {
	st := config.Tile{ID: "s", Widget: "status", Interval: iv, Check: &config.Check{HTTP: "http://x"}}
	ln := config.Tile{ID: "l", Widget: "link", Interval: iv, Href: "http://y"}
	e, _ := newEngine(t, cfg(st, ln), map[string]source.Instant{})
	e.tick(context.Background(), iv)
	testutil.Eq(t, byID(t, e, "s").Status, "ok")
	testutil.Eq(t, byID(t, e, "l").Status, "unknown")
}

func TestTimeseriesPollsSeries(t *testing.T) {
	src := newFake()
	src.set("rx", 3)
	ts := config.Tile{ID: "t", Widget: "timeseries", Interval: iv,
		Series: []config.Binding{{Label: "rx", Source: "prom", Query: "rx", Unit: "B/s"}}}
	e, _ := newEngine(t, cfg(ts), map[string]source.Instant{"prom": src})
	e.tick(context.Background(), iv)
	s := byID(t, e, "t")
	testutil.Eq(t, len(s.Values), 1)
	testutil.Eq(t, *s.Values[0].Value, 3.0)
	testutil.Eq(t, s.Values[0].Unit, "B/s")
}

func TestTimeseriesMultiSeriesStatus(t *testing.T) {
	src := newFake()
	src.set("rx", 10, 60)
	b := config.Binding{Label: "rx", Source: "prom", Query: "rx"}
	plain := config.Tile{ID: "p", Widget: "timeseries", Interval: iv, Series: []config.Binding{b}}
	b.Warn = f64(50)
	warn := config.Tile{ID: "w", Widget: "timeseries", Interval: iv, Series: []config.Binding{b}}
	e, _ := newEngine(t, cfg(plain, warn), map[string]source.Instant{"prom": src})
	e.tick(context.Background(), iv)
	testutil.Eq(t, byID(t, e, "p").Status, "ok")
	testutil.Eq(t, byID(t, e, "w").Status, "warn")
	testutil.Eq(t, byID(t, e, "w").Error, "")
}

func TestSlowSubscriberDoesNotBlock(t *testing.T) {
	src := newFake()
	e, clk := newEngine(t, cfg(stat("a", "prom", "q")), map[string]source.Instant{"prom": src})
	ch, cancel := e.Subscribe()
	defer cancel()
	done := make(chan struct{})
	go func() {
		for i := 0; i < 500; i++ {
			src.set("q", float64(i))
			clk.advance(time.Second)
			e.tick(context.Background(), iv)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("tick blocked on slow subscriber")
	}
	testutil.Eq(t, len(ch), 64)
	// The oldest events were dropped: the newest one is still in the buffer.
	var last TileState
	for len(ch) > 0 {
		last = <-ch
	}
	testutil.Eq(t, *last.Values[0].Value, 499.0)
}

func TestEventsOnlyOnChange(t *testing.T) {
	src := newFake()
	src.set("q", 1)
	e, clk := newEngine(t, cfg(stat("a", "prom", "q")), map[string]source.Instant{"prom": src})
	ch, cancel := e.Subscribe()
	defer cancel()
	e.tick(context.Background(), iv)
	testutil.Eq(t, len(ch), 1)
	clk.advance(time.Second)
	e.tick(context.Background(), iv) // unchanged, last event fresh
	testutil.Eq(t, len(ch), 1)
	clk.advance(iv) // last event now older than interval
	e.tick(context.Background(), iv)
	testutil.Eq(t, len(ch), 2)
	src.set("q", 2)
	clk.advance(time.Second)
	e.tick(context.Background(), iv)
	testutil.Eq(t, len(ch), 3)
}

func TestUnsubscribeClosesChannel(t *testing.T) {
	e, _ := newEngine(t, cfg(), map[string]source.Instant{})
	ch, cancel := e.Subscribe()
	cancel()
	cancel() // idempotent
	_, open := <-ch
	testutil.Eq(t, open, false)
}

func TestApplyKeepsState(t *testing.T) {
	src := newFake()
	src.set("q", 42)
	c := cfg(stat("a", "prom", "q"))
	e, _ := newEngine(t, c, map[string]source.Instant{"prom": src})
	e.tick(context.Background(), iv)
	e.Apply(cfg(stat("a", "prom", "q")), map[string]source.Instant{"prom": src})
	a := byID(t, e, "a")
	testutil.Eq(t, *a.Values[0].Value, 42.0)
	testutil.Eq(t, a.Status, "ok")
}

func TestApplyDropsRemovedAddsUnknown(t *testing.T) {
	src := newFake()
	src.set("q", 1)
	e, _ := newEngine(t, cfg(stat("a", "prom", "q")), map[string]source.Instant{"prom": src})
	e.tick(context.Background(), iv)
	e.Apply(cfg(stat("b", "prom", "q")), map[string]source.Instant{"prom": src})
	snap := e.Snapshot()
	testutil.Eq(t, len(snap), 1)
	testutil.Eq(t, snap[0].ID, "b")
	testutil.Eq(t, snap[0].Status, "unknown")
}

func TestRunPollsImmediatelyAndReappliesLive(t *testing.T) {
	src := newFake()
	src.set("q", 1)
	e, _ := newEngine(t, cfg(stat("a", "prom", "q")), map[string]source.Instant{"prom": src})
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { e.Run(ctx); close(stopped) }()
	waitFor(t, func() bool { return src.count("q") >= 1 })

	src2 := newFake()
	src2.set("q2", 9)
	e.Apply(cfg(stat("b", "prom2", "q2")), map[string]source.Instant{"prom2": src2})
	waitFor(t, func() bool {
		s := e.Snapshot()
		return len(s) == 1 && s[0].ID == "b" && s[0].Status == "ok"
	})
	cancel()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}

func TestValuesAlwaysJSONArray(t *testing.T) {
	st := config.Tile{ID: "s", Widget: "status", Interval: iv, Check: &config.Check{HTTP: "http://x"}}
	e, _ := newEngine(t, cfg(st), map[string]source.Instant{})
	ch, cancel := e.Subscribe()
	defer cancel()
	e.tick(context.Background(), iv)
	for name, s := range map[string]TileState{"snapshot": e.Snapshot()[0], "event": <-ch} {
		b, err := json.Marshal(s)
		testutil.Eq(t, err, nil)
		testutil.Require(t, strings.Contains(string(b), `"values":[]`), name, ": ", string(b))
	}
}

func TestSnapshotIsDeepCopy(t *testing.T) {
	src := newFake()
	src.set("q", 1)
	tile := stat("a", "prom", "q")
	d := 2
	tile.Values[0].Decimals, tile.Values[0].Max = &d, f64(100)
	tile.Check = &config.Check{TCP: "h:1"}
	e, _ := newEngine(t, cfg(tile), map[string]source.Instant{"prom": src})
	e.tick(context.Background(), iv)
	s := e.Snapshot()[0]
	*s.Values[0].Value, *s.Values[0].Max, *s.Values[0].Decimals = 99, 1, 7
	s.Check.Up = false
	a := byID(t, e, "a")
	testutil.Eq(t, *a.Values[0].Value, 1.0)
	testutil.Eq(t, *a.Values[0].Max, 100.0)
	testutil.Eq(t, *a.Values[0].Decimals, 2)
	testutil.Eq(t, a.Check.Up, true)
}

func TestEvaluateSkipsUnqueriedBinding(t *testing.T) {
	old := &TileState{ID: "a", Status: StatusOK, Values: []ValueState{{Value: f64(1), Status: StatusOK}}}
	got := evaluate(old, stat("a", "prom", "changed"), map[queryKey]*queryResult{}, nil, 1)
	testutil.Require(t, got == nil, "tile with unqueried binding must be skipped")
}
