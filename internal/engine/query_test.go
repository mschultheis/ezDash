package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// querySource is a Querier (without Ranger) returning configured results.
type querySource struct {
	mu    sync.Mutex
	res   map[string]source.Result
	errs  map[string]error
	calls map[string]int
}

func newQuerySource() *querySource {
	return &querySource{res: map[string]source.Result{}, errs: map[string]error{}, calls: map[string]int{}}
}

func (q *querySource) set(query string, r source.Result) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.res[query] = r
}

func (q *querySource) fail(query string, err error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.errs[query] = err
}

func (q *querySource) Instant(context.Context, string) ([]source.Sample, error) {
	return nil, errors.New("Instant must not be called on a Querier")
}

func (q *querySource) Query(_ context.Context, query string) (source.Result, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls[query]++
	if err := q.errs[query]; err != nil {
		return source.Result{}, err
	}
	return q.res[query], nil
}

// sample builds a sample with value v and the given label pairs (k, v, k, v...).
func sample(v float64, kv ...string) source.Sample {
	l := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		l[kv[i]] = kv[i+1]
	}
	return source.Sample{Labels: l, Value: &v}
}

func TestRunQueryPrefersQuerier(t *testing.T) {
	q := newQuerySource()
	q.set("x", source.Result{Samples: []source.Sample{sample(1)}, Message: "m"})
	res, err := runQuery(context.Background(), q, "x")
	testutil.Eq(t, err, nil)
	testutil.Eq(t, res.Message, "m")

	f := newFake()
	f.set("y", 2)
	res, err = runQuery(context.Background(), f, "y")
	testutil.Eq(t, err, nil)
	testutil.Eq(t, len(res.Samples), 1)
	testutil.Eq(t, *res.Samples[0].Value, 2.0)
}

func TestTextStatusMessage(t *testing.T) {
	q := newQuerySource()
	q.set("nas", source.Result{Samples: []source.Sample{sample(5)}, Texts: []string{"nas"},
		Status: "warn", Message: "disk 91%"})
	e, _ := newEngine(t, cfg(stat("a", "script", "nas")), map[string]source.Instant{"script": q})
	e.tick(context.Background(), iv)
	a := byID(t, e, "a")
	testutil.Eq(t, a.Values[0].Status, "warn")
	testutil.Eq(t, a.Status, "warn")
	testutil.Eq(t, a.Values[0].Text, "nas")
	testutil.Eq(t, a.Message, "disk 91%")
	testutil.Eq(t, a.Error, "")
	b, err := json.Marshal(a)
	testutil.Eq(t, err, nil)
	testutil.Require(t, strings.Contains(string(b), `"text":"nas"`), string(b))
	testutil.Require(t, strings.Contains(string(b), `"message":"disk 91%"`), string(b))
	testutil.Require(t, !strings.Contains(string(b), "bind"), string(b))
}

func TestReportedStatusAndMessages(t *testing.T) {
	q := newQuerySource()
	q.set("a", source.Result{Samples: []source.Sample{sample(99)}, Status: "ok", Message: "m1"})
	q.set("b", source.Result{Status: "error", Message: "m1"}) // no value
	q.set("c", source.Result{Samples: []source.Sample{sample(1)}, Message: "m2"})
	tile := config.Tile{ID: "s", Widget: "stat", Interval: iv, Values: []config.Binding{
		{Label: "A", Source: "q", Query: "a", Crit: f64(90)},
		{Label: "B", Source: "q", Query: "b"},
		{Label: "C", Source: "q", Query: "c"},
	}}
	e, _ := newEngine(t, cfg(tile), map[string]source.Instant{"q": q})
	e.tick(context.Background(), iv)
	s := byID(t, e, "s")
	testutil.Eq(t, s.Values[0].Status, "error") // threshold beats reported ok
	testutil.Eq(t, s.Values[1].Status, "error") // reported status without value
	testutil.Eq(t, s.Values[2].Status, "ok")
	testutil.Eq(t, s.Message, "m1; m2")
	testutil.Eq(t, s.Error, "")
}

func TestMessageChangeEmitsEvent(t *testing.T) {
	q := newQuerySource()
	q.set("x", source.Result{Samples: []source.Sample{sample(1)}, Texts: []string{"t1"}})
	e, _ := newEngine(t, cfg(stat("a", "q", "x")), map[string]source.Instant{"q": q})
	ch, cancel := e.Subscribe()
	defer cancel()
	e.tick(context.Background(), iv)
	testutil.Eq(t, len(ch), 1)
	q.set("x", source.Result{Samples: []source.Sample{sample(1)}, Texts: []string{"t2"}})
	e.tick(context.Background(), iv)
	testutil.Eq(t, len(ch), 2)
	q.set("x", source.Result{Samples: []source.Sample{sample(1)}, Texts: []string{"t2"}, Message: "hi"})
	e.tick(context.Background(), iv)
	testutil.Eq(t, len(ch), 3)
}

type panicSource struct{}

func (panicSource) Instant(context.Context, string) ([]source.Sample, error) { panic("boom secret") }

func TestPanickingSourceYieldsTileError(t *testing.T) {
	e, _ := newEngine(t, cfg(stat("a", "p", "q")), map[string]source.Instant{"p": panicSource{}})
	e.tick(context.Background(), iv)
	a := byID(t, e, "a")
	testutil.Require(t, a.Error != "", "tile error expected")
	testutil.Require(t, !strings.Contains(a.Error, "boom"), a.Error)
}

type panicRanger struct{ panicSource }

func (panicRanger) Range(context.Context, string, time.Time, time.Time, time.Duration) ([]source.Series, error) {
	panic("boom secret")
}

func TestPanickingRangerYieldsError(t *testing.T) {
	e, _ := newEngine(t, cfg(tsTile("t", config.Binding{Label: "P", Source: "p", Query: "q"})),
		map[string]source.Instant{"p": panicRanger{}})
	_, err := e.TileRange(context.Background(), "t", time.Hour)
	testutil.Require(t, err != nil, "range error expected")
	testutil.Require(t, !strings.Contains(err.Error(), "boom"), err.Error())
}
