package history

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// t0 is a fixed, 5-minute-aligned reference time.
var t0 = time.Unix(1_800_000_000, 0)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) Set(t time.Time) { c.mu.Lock(); c.t = t; c.mu.Unlock() }

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuf) Write(p []byte) (int, error) { b.mu.Lock(); defer b.mu.Unlock(); return b.b.Write(p) }
func (b *syncBuf) String() string              { b.mu.Lock(); defer b.mu.Unlock(); return b.b.String() }

type env struct {
	path  string
	clock *fakeClock
	log   *syncBuf
	opts  Options
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{path: filepath.Join(t.TempDir(), "data", "history.ezh"), clock: &fakeClock{t: t0}, log: &syncBuf{}}
	e.opts = Options{
		Policy: Policy{Retention: 7 * 24 * time.Hour, Raw: 24 * time.Hour, Resolution: 5 * time.Minute},
		Now:    e.clock.Now,
		Log:    newEnvLog(e.log),
	}
	return e
}

func newEnvLog(b *syncBuf) *slog.Logger {
	return slog.New(slog.NewTextHandler(b, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func (e *env) open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(e.path, e.opts)
	testutil.Require(t, err == nil, "open: ", err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func f(v float64) *float64 { return &v }

func val(labels map[string]string, v float64) source.Result {
	return source.Result{Samples: []source.Sample{{Labels: labels, Value: f(v)}}}
}

// flat renders series as "labels: t=v t=v" lines for compact comparisons.
func flat(ss []source.Series) string {
	var b strings.Builder
	for _, s := range ss {
		b.WriteString(canonLabels(s.Labels))
		b.WriteString(":")
		for _, p := range s.Points {
			b.WriteString(" ")
			b.WriteString(time.Unix(p.T, 0).Sub(t0).String())
			b.WriteString("=")
			b.WriteString(fmtF(*p.V))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func TestRecordRangeRoundTrip(t *testing.T) {
	e := newEnv(t)
	s := e.open(t)
	for i := range 10 {
		at := t0.Add(time.Duration(i*30) * time.Second)
		e.clock.Set(at)
		s.Record("prom", "up", at, val(map[string]string{"job": "a"}, float64(i)))
	}
	got := s.Range("prom", "up", t0, t0.Add(5*time.Minute), time.Minute)
	testutil.Eq(t, len(got), 1)
	testutil.Eq(t, got[0].Labels, map[string]string{"job": "a"})
	// Grid t0, t0+1m, ...: bucket (t-60s, t] holds points i=2k-1 and i=2k.
	testutil.Eq(t, flat(got), "job=a: 0s=0 1m0s=1.5 2m0s=3.5 3m0s=5.5 4m0s=7.5 5m0s=9\n")
	testutil.Eq(t, len(s.Range("prom", "other", t0, t0.Add(5*time.Minute), time.Minute)), 0)
}

func TestReopenKeepsData(t *testing.T) {
	e := newEnv(t)
	s := e.open(t)
	for i := range 20 {
		at := t0.Add(time.Duration(i*15) * time.Second)
		e.clock.Set(at)
		s.Record("prom", "q", at, source.Result{Samples: []source.Sample{
			{Labels: map[string]string{"x": "1"}, Value: f(float64(i))},
			{Labels: nil, Value: f(float64(-i))},
			{Labels: map[string]string{"x": "nil"}},
		}})
	}
	want := flat(s.Range("prom", "q", t0, t0.Add(5*time.Minute), 30*time.Second))
	testutil.Require(t, s.Close() == nil, "close")
	s2 := e.open(t)
	got := s2.Range("prom", "q", t0, t0.Add(5*time.Minute), 30*time.Second)
	testutil.Eq(t, flat(got), want)
	testutil.Eq(t, len(got), 2)
	testutil.Require(t, got[0].Labels != nil && len(got[0].Labels) == 0, "empty labels must be a non-nil map: ", got[0].Labels)
}

func TestMaxSeries(t *testing.T) {
	e := newEnv(t)
	e.opts.MaxSeries = 2
	s := e.open(t)
	for i := range 5 {
		at := t0.Add(time.Duration(i*15) * time.Second)
		e.clock.Set(at)
		for _, n := range []string{"a", "b", "c"} {
			s.Record("prom", "q", at, val(map[string]string{"n": n}, float64(i)))
		}
	}
	got := s.Range("prom", "q", t0, t0.Add(time.Minute), 15*time.Second)
	testutil.Eq(t, flat(got), "n=a: 0s=0 15s=1 30s=2 45s=3 1m0s=4\nn=b: 0s=0 15s=1 30s=2 45s=3 1m0s=4\n")
	testutil.Eq(t, strings.Count(e.log.String(), "series limit"), 1)
}

func TestScriptPointsBackfill(t *testing.T) {
	e := newEnv(t)
	s := e.open(t)
	at := t0.Add(10 * time.Minute)
	e.clock.Set(at)
	lbl := map[string]string{"name": "temp"}
	s.Record("nas", "", at.Add(-time.Minute), val(lbl, 100))
	s.Record("nas", "", at, source.Result{
		Samples: []source.Sample{{Labels: lbl}}, // no current value
		Points: [][]source.Point{{
			{T: at.Add(-3 * time.Minute).Unix(), V: f(1)},
			{T: at.Add(-2 * time.Minute).Unix(), V: f(2)},
			{T: at.Add(-time.Minute).Unix(), V: f(3)}, // replaces 100
			{T: at.Add(-30 * time.Second).Unix(), V: nil},
			{T: at.Add(-8 * 24 * time.Hour).Unix(), V: f(9)}, // beyond retention
		}},
	})
	got := s.Range("nas", "", at.Add(-time.Hour), at, time.Minute)
	testutil.Eq(t, flat(got), "name=temp: 7m0s=1 8m0s=2 9m0s=3 10m0s=3\n") // 10m via lookback
}

func TestCompactDownsamples(t *testing.T) {
	e := newEnv(t)
	e.opts.Policy = Policy{Retention: 27 * time.Hour, Raw: 24 * time.Hour, Resolution: 5 * time.Minute}
	s := e.open(t)
	now := t0.Add(30 * time.Hour)
	e.clock.Set(now)
	for i := range 30 * 60 { // one point per minute over 30 h
		at := t0.Add(time.Duration(i) * time.Minute).Add(7 * time.Second)
		s.Record("p", "q", at, val(nil, float64(i)))
	}
	testutil.Require(t, s.Compact() == nil, "compact")

	cutoff := now.Add(-24*time.Hour).Unix() / 300 * 300
	retain := now.Add(-27 * time.Hour).Unix()
	pts := s.snapshot()["p\x00q\x00"]
	testutil.Require(t, len(pts) > 0, "no points")
	var raw, ds int
	for _, p := range pts {
		testutil.Require(t, p.t >= retain, "point older than retention: ", p.t-retain)
		if p.t >= cutoff {
			raw++
			continue
		}
		ds++
		testutil.Eq(t, p.t%300, int64(0))
		// The minute points i with t0+i*60+7 in [p.t, p.t+300) are i = k..k+4, mean k+2.
		k := (p.t - t0.Unix()) / 60
		testutil.Eq(t, p.v, float64(k+2))
	}
	testutil.Eq(t, raw, 24*60)
	testutil.Eq(t, ds, 3*12)

	before, _ := os.ReadFile(e.path)
	snap := s.snapshot()
	testutil.Require(t, s.Compact() == nil, "compact 2")
	after, _ := os.ReadFile(e.path)
	testutil.Eq(t, s.snapshot(), snap)
	testutil.Require(t, bytes.Equal(before, after), "second compaction changed the file")
}

func TestRunFlushesWithoutReaders(t *testing.T) {
	e := newEnv(t)
	e.opts.FlushEvery = 20 * time.Millisecond
	s := e.open(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	st, err := os.Stat(e.path)
	testutil.Require(t, err == nil, "stat: ", err)
	size0 := st.Size()
	s.Record("p", "q", t0, val(nil, 1))
	deadline := time.Now().Add(2 * time.Second)
	for {
		st, _ = os.Stat(e.path)
		if st.Size() > size0 {
			break
		}
		testutil.Require(t, time.Now().Before(deadline), "file did not grow")
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
	s2, err := Open(e.path, e.opts) // lock released by Close inside Run
	testutil.Require(t, err == nil, "reopen: ", err)
	defer s2.Close()
	testutil.Eq(t, len(s2.Range("p", "q", t0, t0, 15*time.Second)), 1)
}

func fmtF(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// snapshot copies all in-memory points keyed by "src\x00query\x00labels".
func (s *Store) snapshot() map[string][]pt {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := map[string][]pt{}
	for _, se := range s.series {
		m[se.src+"\x00"+se.query+"\x00"+canonLabels(se.labels)] = append([]pt(nil), se.points...)
	}
	return m
}

func TestFutureTimestampsDropped(t *testing.T) {
	e := newEnv(t)
	s := e.open(t)
	lbl := map[string]string{"name": "x"}
	s.Record("nas", "", t0, source.Result{
		Samples: []source.Sample{{Labels: lbl}},
		Points: [][]source.Point{{
			{T: t0.Add(-time.Minute).UnixMilli(), V: f(1)}, // milliseconds by mistake
			{T: t0.Add(-time.Minute).Unix(), V: f(2)},
			{T: t0.Add(30 * time.Second).Unix(), V: f(3)},                 // small clock skew: kept
			{T: t0.Add(5 * time.Minute).Add(time.Second).Unix(), V: f(4)}, // > now+max(5m,1m)
		}},
	})
	testutil.Eq(t, len(s.snapshot()["nas\x00\x00name=x"]), 2)

	// Points that became "future" (clock stepped back) are dropped by Compact.
	e.clock.Set(t0.Add(-time.Hour))
	testutil.Require(t, s.Compact() == nil, "compact")
	testutil.Eq(t, len(s.snapshot()), 0)
}
