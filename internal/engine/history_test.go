package engine

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

type recCall struct {
	src, query string
	at         time.Time
	res        source.Result
}

type rangeCall struct {
	src, query string
	start, end time.Time
	step       time.Duration
}

// fakeHistory records Record calls and answers Range with rng (or nothing).
type fakeHistory struct {
	mu     sync.Mutex
	recs   []recCall
	ranges []rangeCall
	rng    func(src, query string, start, end time.Time, step time.Duration) []source.Series
}

func (h *fakeHistory) Record(src, query string, at time.Time, res source.Result) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.recs = append(h.recs, recCall{src, query, at, res})
}

func (h *fakeHistory) Range(src, query string, start, end time.Time, step time.Duration) []source.Series {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ranges = append(h.ranges, rangeCall{src, query, start, end, step})
	if h.rng == nil {
		return nil
	}
	return h.rng(src, query, start, end, step)
}

func (h *fakeHistory) records() []recCall {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]recCall(nil), h.recs...)
}

// gridSeries returns one series with a value on every grid point start+k·step ≤ end.
func gridSeries(start, end time.Time, step time.Duration, v float64, kv ...string) source.Series {
	s := sample(v, kv...)
	var ps []source.Point
	for t := start; !t.After(end); t = t.Add(step) {
		ps = append(ps, source.Point{T: t.Unix(), V: f64(v)})
	}
	return source.Series{Labels: s.Labels, Points: ps}
}

// gridRanger is an Instant+Ranger source answering every range query on the grid.
type gridRanger struct{ fakeSource }

func (g *gridRanger) Range(_ context.Context, _ string, start, end time.Time, step time.Duration) ([]source.Series, error) {
	return []source.Series{gridSeries(start, end, step, 1)}, nil
}

func TestRecordsOnlyNonRanger(t *testing.T) {
	prom := newRangeFake()
	prom.set("up", 1)
	q := newQuerySource()
	points := [][]source.Point{{{T: 100, V: f64(3)}, {T: 115, V: f64(4)}}}
	q.set("s", source.Result{Samples: []source.Sample{sample(4, "k", "v")}, Points: points})
	tile := config.Tile{ID: "a", Widget: "stat", Interval: iv, Values: []config.Binding{
		{Label: "P", Source: "prom", Query: "up"},
		{Label: "S", Source: "script", Query: "s"},
	}}
	e, clk := newEngine(t, cfg(tile), map[string]source.Instant{"prom": prom, "script": q})
	h := &fakeHistory{}
	e.SetHistory(h)
	e.tick(context.Background(), iv)
	recs := h.records()
	testutil.Eq(t, len(recs), 1)
	testutil.Eq(t, recs[0].src, "script")
	testutil.Eq(t, recs[0].query, "s")
	testutil.Eq(t, recs[0].at, clk.now())
	testutil.Eq(t, recs[0].res.Points, points)
}

func TestNoRecordOnErrorOrWithoutHistory(t *testing.T) {
	q := newQuerySource()
	q.set("s", source.Result{Samples: []source.Sample{sample(1)}})
	e, _ := newEngine(t, cfg(stat("a", "q", "s")), map[string]source.Instant{"q": q})
	e.tick(context.Background(), iv) // no history set: must not panic
	h := &fakeHistory{}
	e.SetHistory(h)
	q.fail("s", context.DeadlineExceeded)
	e.tick(context.Background(), iv)
	testutil.Eq(t, len(h.records()), 0)
	e.SetHistory(nil)
	q.fail("s", nil)
	e.tick(context.Background(), iv)
	testutil.Eq(t, len(h.records()), 0)
}

func TestPollsWithoutSubscribers(t *testing.T) {
	q := newQuerySource()
	q.set("s", source.Result{Samples: []source.Sample{sample(1)}})
	tile := stat("a", "q", "s")
	tile.Interval = 20 * time.Millisecond
	e, _ := newEngine(t, cfg(tile), map[string]source.Instant{"q": q})
	h := &fakeHistory{}
	e.SetHistory(h)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { e.Run(ctx); close(stopped) }()
	waitFor(t, func() bool { return len(h.records()) >= 3 })
	cancel()
	<-stopped
	for _, r := range h.records() {
		testutil.Eq(t, r.src, "q")
	}
}

func TestRangeFromHistory(t *testing.T) {
	q := newQuerySource()
	h := &fakeHistory{rng: func(_, _ string, _, _ time.Time, _ time.Duration) []source.Series {
		return []source.Series{{Points: pts(0, 1, 15, 2)}}
	}}
	e, clk := newEngine(t, cfg(tsTile("t", config.Binding{Label: "H", Source: "q", Query: "s", Unit: "%"})),
		map[string]source.Instant{"q": q})
	e.SetHistory(h)
	r, err := e.TileRange(context.Background(), "t", time.Hour)
	testutil.Eq(t, err, nil)
	testutil.Eq(t, r.Labels, []string{"H"})
	testutil.Eq(t, r.Units, []string{"%"})
	testutil.Eq(t, vals(r.Data[1]), []any{1.0, 2.0})

	// Same window as a Prometheus binding would get.
	prom := newRangeFake()
	pe, _ := newEngine(t, cfg(tsTile("t", config.Binding{Label: "P", Source: "p", Query: "x"})),
		map[string]source.Instant{"p": prom})
	pe.TileRange(context.Background(), "t", time.Hour)
	testutil.Eq(t, len(h.ranges), 1)
	got := h.ranges[0]
	testutil.Eq(t, got.src, "q")
	testutil.Eq(t, got.query, "s")
	testutil.Eq(t, got.start, prom.starts[0])
	testutil.Eq(t, got.end, prom.ends[0])
	testutil.Eq(t, got.step, Step(time.Hour))
	testutil.Require(t, !got.end.After(clk.now()), "end must not be in the future")
}

func TestMixedRangeAligned(t *testing.T) {
	prom := &gridRanger{fakeSource: *newFake()}
	q := newQuerySource()
	h := &fakeHistory{rng: func(_, _ string, start, end time.Time, step time.Duration) []source.Series {
		return []source.Series{gridSeries(start, end, step, 2)}
	}}
	e, _ := newEngine(t, cfg(tsTile("t",
		config.Binding{Label: "P", Source: "prom", Query: "a"},
		config.Binding{Label: "H", Source: "script", Query: "b"})),
		map[string]source.Instant{"prom": prom, "script": q})
	e.SetHistory(h)
	r, err := e.TileRange(context.Background(), "t", time.Hour)
	testutil.Eq(t, err, nil)
	testutil.Eq(t, r.Labels, []string{"P", "H"})
	testutil.Eq(t, len(r.Data[0]), 241)
	for c := 1; c < len(r.Data); c++ {
		for i, v := range r.Data[c] {
			testutil.Require(t, v != nil, "column ", c, " row ", i, " is null")
		}
	}
}

func TestNonRangerWithoutHistory(t *testing.T) {
	e, _ := newEngine(t, cfg(tsTile("t", config.Binding{Label: "A", Source: "q", Query: "a"})),
		map[string]source.Instant{"q": newQuerySource()})
	_, err := e.TileRange(context.Background(), "t", 0)
	if err == nil || err.Error() != "source does not support history" {
		t.Fatalf("got %v", err)
	}
}
