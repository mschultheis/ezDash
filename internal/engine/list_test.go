package engine

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func listTile(id string, bs ...config.Binding) config.Tile {
	return config.Tile{ID: id, Widget: "list", Interval: iv, Values: bs}
}

func labels(vs []ValueState) []string {
	out := []string{}
	for _, v := range vs {
		out = append(out, v.Label)
	}
	return out
}

func statuses(vs []ValueState) []string {
	out := []string{}
	for _, v := range vs {
		out = append(out, v.Status)
	}
	return out
}

func cpuRAM() (*querySource, config.Tile) {
	q := newQuerySource()
	q.set("cpu", source.Result{Samples: []source.Sample{
		sample(96, "instance", "c"), sample(50, "instance", "a"), sample(85, "instance", "b"),
	}})
	q.set("ram", source.Result{Samples: []source.Sample{sample(10, "instance", "x")}})
	tile := listTile("l",
		config.Binding{Label: "CPU", Source: "q", Query: "cpu", Unit: "%", Warn: f64(80), Crit: f64(95)},
		config.Binding{Label: "RAM", Source: "q", Query: "ram", Warn: f64(5)})
	return q, tile
}

func TestColumnLabel(t *testing.T) {
	testutil.Eq(t, columnLabel("CPU", map[string]string{"instance": "a"}, false), "CPU")
	testutil.Eq(t, columnLabel("CPU", map[string]string{"instance": "a"}, true), "CPU a")
	testutil.Eq(t, columnLabel("Net", map[string]string{"node": "n1", "dev": "x"}, true), "Net dev=x,node=n1")
	testutil.Eq(t, columnLabel("", map[string]string{"k": "v"}, true), "v")
	testutil.Eq(t, columnLabel("X", map[string]string{}, true), "X")
}

func TestListExpandsSeries(t *testing.T) {
	q, tile := cpuRAM()
	e, _ := newEngine(t, cfg(tile), map[string]source.Instant{"q": q})
	e.tick(context.Background(), iv)
	s := byID(t, e, "l")
	testutil.Eq(t, labels(s.Values), []string{"CPU a", "CPU b", "CPU c", "RAM"})
	testutil.Eq(t, statuses(s.Values), []string{"ok", "warn", "error", "warn"})
	testutil.Eq(t, *s.Values[0].Value, 50.0)
	testutil.Eq(t, s.Values[0].Unit, "%")
	testutil.Eq(t, s.Status, "error")
	testutil.Eq(t, s.Stale, false)
	testutil.Eq(t, s.Error, "")
}

func TestListEmptyBindingAndText(t *testing.T) {
	q := newQuerySource()
	q.set("a", source.Result{Samples: []source.Sample{sample(1, "n", "x"), sample(2, "n", "y")},
		Texts: []string{"tx", "ty"}, Status: "warn"})
	e, _ := newEngine(t, cfg(listTile("l",
		config.Binding{Label: "A", Source: "q", Query: "a"},
		config.Binding{Label: "B", Source: "q", Query: "none"})),
		map[string]source.Instant{"q": q})
	e.tick(context.Background(), iv)
	s := byID(t, e, "l")
	testutil.Eq(t, labels(s.Values), []string{"A x", "A y", "B"})
	testutil.Eq(t, s.Values[0].Text, "tx")
	testutil.Eq(t, s.Values[1].Text, "ty")
	testutil.Eq(t, statuses(s.Values), []string{"warn", "warn", "unknown"})
	testutil.Require(t, s.Values[2].Value == nil, "empty binding row has no value")
}

func TestListStaleKeepsRows(t *testing.T) {
	q, tile := cpuRAM()
	e, _ := newEngine(t, cfg(tile), map[string]source.Instant{"q": q})
	e.tick(context.Background(), iv)
	q.fail("cpu", errors.New("connection refused"))
	q.set("ram", source.Result{Samples: []source.Sample{sample(1)}})
	e.tick(context.Background(), iv)
	s := byID(t, e, "l")
	testutil.Eq(t, labels(s.Values), []string{"CPU a", "CPU b", "CPU c", "RAM"})
	testutil.Eq(t, *s.Values[0].Value, 50.0)
	testutil.Eq(t, *s.Values[2].Value, 96.0)
	testutil.Eq(t, *s.Values[3].Value, 1.0)
	testutil.Eq(t, s.Values[3].Status, "ok")
	testutil.Eq(t, s.Stale, true)
	testutil.Eq(t, s.Status, "error")
	testutil.Eq(t, s.Error, "connection refused")
}

func TestListCap(t *testing.T) {
	q := newQuerySource()
	var ss []source.Sample
	for i := 0; i < 25; i++ {
		ss = append(ss, sample(float64(i), "i", fmt.Sprintf("%02d", i)))
	}
	q.set("many", source.Result{Samples: ss})
	e, _ := newEngine(t, cfg(listTile("l", config.Binding{Label: "N", Source: "q", Query: "many"})),
		map[string]source.Instant{"q": q})
	e.tick(context.Background(), iv)
	s := byID(t, e, "l")
	testutil.Eq(t, len(s.Values), 20)
	testutil.Eq(t, s.Values[19].Label, "N 19")
	testutil.Eq(t, s.Message, "+5 rows hidden")
	testutil.Eq(t, s.Error, "")
	testutil.Eq(t, s.Status, "ok")
}

func TestListApplyKeepsRows(t *testing.T) {
	q, tile := cpuRAM()
	e, _ := newEngine(t, cfg(tile), map[string]source.Instant{"q": q})
	e.tick(context.Background(), iv)
	tile.Values = tile.Values[:1] // drop RAM
	tile.Values[0].Crit = nil
	e.Apply(cfg(tile), map[string]source.Instant{"q": q})
	s := byID(t, e, "l")
	testutil.Eq(t, labels(s.Values), []string{"CPU a", "CPU b", "CPU c"})
	testutil.Eq(t, statuses(s.Values), []string{"ok", "warn", "warn"})

	// A new list tile starts with one unknown row per binding.
	e.Apply(cfg(listTile("n", config.Binding{Label: "X", Source: "q", Query: "x"})), map[string]source.Instant{"q": q})
	n := byID(t, e, "n")
	testutil.Eq(t, labels(n.Values), []string{"X"})
	testutil.Eq(t, n.Status, "unknown")
}

func TestListRangeLabelsMatchRows(t *testing.T) {
	q, tile := cpuRAM()
	tile.Sparkline, tile.Range = true, time.Hour
	h := &fakeHistory{rng: func(_, query string, start, end time.Time, step time.Duration) []source.Series {
		if query == "cpu" { // deliberately in a different order than the instant result
			return []source.Series{
				gridSeries(start, end, step, 1, "instance", "b"),
				gridSeries(start, end, step, 1, "instance", "c"),
				gridSeries(start, end, step, 1, "instance", "a"),
			}
		}
		return []source.Series{gridSeries(start, end, step, 1, "instance", "x")}
	}}
	e, _ := newEngine(t, cfg(tile), map[string]source.Instant{"q": q})
	e.SetHistory(h)
	e.tick(context.Background(), iv)
	r, err := e.TileRange(context.Background(), "l", 0)
	testutil.Eq(t, err, nil)
	testutil.Eq(t, r.Labels, labels(byID(t, e, "l").Values))
	testutil.Eq(t, r.Units, []string{"%", "%", "%", ""})
}

func TestListWithoutSparklineHasNoGraph(t *testing.T) {
	q, tile := cpuRAM()
	e, _ := newEngine(t, cfg(tile), map[string]source.Instant{"q": q})
	e.SetHistory(&fakeHistory{})
	if _, err := e.TileRange(context.Background(), "l", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}
