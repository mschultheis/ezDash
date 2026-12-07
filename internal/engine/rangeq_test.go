package engine

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// rangeFake is an Instant+Ranger source returning configured series per query.
type rangeFake struct {
	fakeSource
	rmu    sync.Mutex
	series map[string][]source.Series
	rcalls int
	rerr   error
	starts []time.Time
	ends   []time.Time
}

func newRangeFake() *rangeFake {
	return &rangeFake{fakeSource: *newFake(), series: map[string][]source.Series{}}
}

func (f *rangeFake) Range(_ context.Context, q string, start, end time.Time, _ time.Duration) ([]source.Series, error) {
	f.rmu.Lock()
	defer f.rmu.Unlock()
	f.rcalls++
	f.starts = append(f.starts, start)
	f.ends = append(f.ends, end)
	if f.rerr != nil {
		return nil, f.rerr
	}
	return f.series[q], nil
}

func (f *rangeFake) calls() int {
	f.rmu.Lock()
	defer f.rmu.Unlock()
	return f.rcalls
}

func pts(tv ...float64) []source.Point {
	var out []source.Point
	for i := 0; i+1 < len(tv); i += 2 {
		p := source.Point{T: int64(tv[i])}
		v := tv[i+1]
		p.V = &v
		out = append(out, p)
	}
	return out
}

func tsTile(id string, bs ...config.Binding) config.Tile {
	return config.Tile{ID: id, Widget: "timeseries", Interval: iv, Range: time.Hour, Series: bs}
}

func vals(col []*float64) []any {
	out := []any{}
	for _, v := range col {
		if v == nil {
			out = append(out, nil)
		} else {
			out = append(out, *v)
		}
	}
	return out
}

func TestAlignUnion(t *testing.T) {
	src := newRangeFake()
	src.series["a"] = []source.Series{{Points: pts(0, 1, 15, 2, 30, 3)}}
	src.series["b"] = []source.Series{{Points: pts(15, 20, 30, 30, 45, 40)}}
	e, _ := newEngine(t, cfg(tsTile("t",
		config.Binding{Label: "A", Source: "p", Query: "a", Unit: "%"},
		config.Binding{Label: "B", Source: "p", Query: "b", Unit: "B/s"})),
		map[string]source.Instant{"p": src})
	r, err := e.TileRange(context.Background(), "t", 0)
	testutil.Eq(t, err, nil)
	testutil.Eq(t, r.Labels, []string{"A", "B"})
	testutil.Eq(t, r.Units, []string{"%", "B/s"})
	testutil.Eq(t, vals(r.Data[0]), []any{0.0, 15.0, 30.0, 45.0})
	testutil.Eq(t, vals(r.Data[1]), []any{1.0, 2.0, 3.0, nil})
	testutil.Eq(t, vals(r.Data[2]), []any{nil, 20.0, 30.0, 40.0})
}

func TestAlignZeroSeriesBinding(t *testing.T) {
	src := newRangeFake()
	src.series["a"] = []source.Series{{Points: pts(0, 1, 15, 2)}}
	src.series["c"] = []source.Series{{Points: pts(15, 5)}}
	e, _ := newEngine(t, cfg(tsTile("t",
		config.Binding{Label: "A", Source: "p", Query: "a", Unit: "%"},
		config.Binding{Label: "B", Source: "p", Query: "b", Unit: "B/s"}, // no series
		config.Binding{Label: "C", Source: "p", Query: "c"})),
		map[string]source.Instant{"p": src})
	r, err := e.TileRange(context.Background(), "t", 0)
	testutil.Eq(t, err, nil)
	testutil.Eq(t, r.Labels, []string{"A", "B", "C"})
	testutil.Eq(t, r.Units, []string{"%", "B/s", ""})
	testutil.Eq(t, len(r.Data), 4)
	testutil.Eq(t, vals(r.Data[1]), []any{1.0, 2.0})
	testutil.Eq(t, vals(r.Data[2]), []any{nil, nil})
	testutil.Eq(t, vals(r.Data[3]), []any{nil, 5.0})
}

func TestStep(t *testing.T) {
	testutil.Eq(t, Step(6*time.Hour), 90*time.Second)
	testutil.Eq(t, Step(time.Hour), 15*time.Second)
	testutil.Eq(t, Step(7*24*time.Hour), 2520*time.Second)
}

func TestCache(t *testing.T) {
	src := newRangeFake()
	src.series["a"] = []source.Series{{Points: pts(0, 1)}}
	e, clk := newEngine(t, cfg(tsTile("t", config.Binding{Label: "A", Source: "p", Query: "a"})),
		map[string]source.Instant{"p": src})
	r1, err := e.TileRange(context.Background(), "t", time.Hour)
	testutil.Eq(t, err, nil)
	clk.advance(5 * time.Second)
	r2, _ := e.TileRange(context.Background(), "t", time.Hour)
	testutil.Eq(t, src.calls(), 1)
	testutil.Eq(t, r1, r2)
	clk.advance(11 * time.Second) // past Step(1h)=15s
	e.TileRange(context.Background(), "t", time.Hour)
	testutil.Eq(t, src.calls(), 2)
	// different range is a different key
	e.TileRange(context.Background(), "t", 2*time.Hour)
	testutil.Eq(t, src.calls(), 3)
}

func TestCacheAlignedWindow(t *testing.T) {
	for _, rng := range []time.Duration{time.Hour, 7 * 24 * time.Hour} {
		src := newRangeFake()
		e, _ := newEngine(t, cfg(tsTile("t", config.Binding{Label: "A", Source: "p", Query: "a"})),
			map[string]source.Instant{"p": src})
		e.TileRange(context.Background(), "t", rng)
		step := int64(Step(rng) / time.Second)
		testutil.Eq(t, src.starts[0].Unix()%step, int64(0))
		testutil.Eq(t, src.ends[0].Unix()%step, int64(0))
		testutil.Eq(t, src.ends[0].Sub(src.starts[0]), rng)
	}
}

func TestRangeQuantisedToMinutes(t *testing.T) {
	src := newRangeFake()
	e, _ := newEngine(t, cfg(tsTile("t", config.Binding{Label: "A", Source: "p", Query: "a"})),
		map[string]source.Instant{"p": src})
	for _, d := range []time.Duration{time.Hour, time.Hour + 17*time.Second, time.Hour + 59*time.Second} {
		e.TileRange(context.Background(), "t", d)
	}
	testutil.Eq(t, src.calls(), 1)
	testutil.Eq(t, len(e.rcache), 1)
	e.TileRange(context.Background(), "t", time.Second) // below a minute -> 1m
	testutil.Eq(t, src.ends[1].Sub(src.starts[1]), time.Minute)
}

func TestCacheCapped(t *testing.T) {
	src := newRangeFake()
	e, _ := newEngine(t, cfg(tsTile("t", config.Binding{Label: "A", Source: "p", Query: "a"})),
		map[string]source.Instant{"p": src})
	for i := 1; i <= maxRangeCache+50; i++ {
		e.TileRange(context.Background(), "t", time.Duration(i)*time.Minute)
		if len(e.rcache) > maxRangeCache {
			t.Fatalf("cache has %d entries", len(e.rcache))
		}
	}
	testutil.Eq(t, len(e.rcache), maxRangeCache)
}

func TestExpiredPruned(t *testing.T) {
	src := newRangeFake()
	e, clk := newEngine(t, cfg(tsTile("t", config.Binding{Label: "A", Source: "p", Query: "a"})),
		map[string]source.Instant{"p": src})
	e.TileRange(context.Background(), "t", time.Hour)
	e.TileRange(context.Background(), "t", 2*time.Hour)
	testutil.Eq(t, len(e.rcache), 2)
	clk.advance(time.Minute) // both expired (steps 15s, 30s)
	e.TileRange(context.Background(), "t", 3*time.Hour)
	testutil.Eq(t, len(e.rcache), 1)
}

func TestApplyInvalidatesCache(t *testing.T) {
	src := newRangeFake()
	c := cfg(tsTile("t", config.Binding{Label: "A", Source: "p", Query: "a"}))
	srcs := map[string]source.Instant{"p": src}
	e, _ := newEngine(t, c, srcs)
	e.TileRange(context.Background(), "t", time.Hour)
	e.Apply(c, srcs)
	e.TileRange(context.Background(), "t", time.Hour)
	testutil.Eq(t, src.calls(), 2)
}

func TestUnknownTile(t *testing.T) {
	e, _ := newEngine(t, cfg(), map[string]source.Instant{})
	_, err := e.TileRange(context.Background(), "nope", 0)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestTileWithoutGraph(t *testing.T) {
	e, _ := newEngine(t, cfg(stat("s", "p", "q"), config.Tile{ID: "l", Widget: "link"}),
		map[string]source.Instant{"p": newRangeFake()})
	for _, id := range []string{"s", "l"} {
		if _, err := e.TileRange(context.Background(), id, 0); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s: got %v", id, err)
		}
	}
}

func TestSparklineStat(t *testing.T) {
	src := newRangeFake()
	src.series["q"] = []source.Series{{Points: pts(0, 5)}}
	s := stat("s", "p", "q")
	s.Sparkline = true
	e, _ := newEngine(t, cfg(s), map[string]source.Instant{"p": src})
	r, err := e.TileRange(context.Background(), "s", 0)
	testutil.Eq(t, err, nil)
	testutil.Eq(t, r.Labels, []string{"s"})
}

func TestNonRangerSource(t *testing.T) {
	e, _ := newEngine(t, cfg(tsTile("t", config.Binding{Label: "A", Source: "p", Query: "a"})),
		map[string]source.Instant{"p": newFake()})
	_, err := e.TileRange(context.Background(), "t", 0)
	if err == nil || err.Error() != "source does not support history" {
		t.Fatalf("got %v", err)
	}
}

func TestRangeErrorNotCached(t *testing.T) {
	src := newRangeFake()
	src.rerr = errors.New("boom")
	e, _ := newEngine(t, cfg(tsTile("t", config.Binding{Label: "A", Source: "p", Query: "a"})),
		map[string]source.Instant{"p": src})
	if _, err := e.TileRange(context.Background(), "t", 0); err == nil || err.Error() != "boom" {
		t.Fatalf("got %v", err)
	}
	src.rmu.Lock()
	src.rerr = nil
	src.rmu.Unlock()
	if _, err := e.TileRange(context.Background(), "t", 0); err != nil {
		t.Fatal(err)
	}
	testutil.Eq(t, src.calls(), 2)
}

func TestMultiSeriesLabels(t *testing.T) {
	src := newRangeFake()
	src.series["a"] = []source.Series{
		{Labels: map[string]string{"node": "n2", "dev": "x"}, Points: pts(0, 2)},
		{Labels: map[string]string{"node": "n1", "dev": "x"}, Points: pts(0, 1)},
	}
	src.series["b"] = []source.Series{{Labels: map[string]string{"k": "v"}, Points: pts(0, 9)}}
	e, _ := newEngine(t, cfg(tsTile("t",
		config.Binding{Label: "Net", Source: "p", Query: "a", Unit: "B"},
		config.Binding{Label: "Solo", Source: "p", Query: "b"})),
		map[string]source.Instant{"p": src})
	r, err := e.TileRange(context.Background(), "t", 0)
	testutil.Eq(t, err, nil)
	testutil.Eq(t, r.Labels, []string{"Net dev=x,node=n1", "Net dev=x,node=n2", "Solo"})
	testutil.Eq(t, r.Units, []string{"B", "B", ""})
	testutil.Eq(t, vals(r.Data[1]), []any{1.0})
}

func TestEmptyResultJSON(t *testing.T) {
	e, _ := newEngine(t, cfg(tsTile("t", config.Binding{Label: "A", Source: "p", Query: "none"})),
		map[string]source.Instant{"p": newRangeFake()})
	r, err := e.TileRange(context.Background(), "t", 0)
	testutil.Eq(t, err, nil)
	b, _ := json.Marshal(r)
	// A binding without series still yields its (empty) column.
	testutil.Eq(t, string(b), `{"labels":["A"],"units":[""],"data":[[],[]]}`)
}

func TestNullGapJSON(t *testing.T) {
	src := newRangeFake()
	src.series["a"] = []source.Series{{Points: []source.Point{{T: 0}, {T: 15, V: f64(1)}}}}
	e, _ := newEngine(t, cfg(tsTile("t", config.Binding{Label: "A", Source: "p", Query: "a"})),
		map[string]source.Instant{"p": src})
	r, _ := e.TileRange(context.Background(), "t", 0)
	b, _ := json.Marshal(r)
	testutil.Eq(t, string(b), `{"labels":["A"],"units":[""],"data":[[0,15],[null,1]]}`)
}
