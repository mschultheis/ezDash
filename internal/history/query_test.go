package history

import (
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestLookbackFillsGrid(t *testing.T) {
	e := newEnv(t)
	s := e.open(t)
	// Points every 30 s for 10 min, a 10 min pause, then 10 min again.
	for i := range 60 {
		if i >= 20 && i < 40 {
			continue
		}
		at := t0.Add(time.Duration(i*30) * time.Second)
		e.clock.Set(at)
		s.Record("p", "q", at, val(nil, float64(i)))
	}
	end := t0.Add(30*time.Minute - 30*time.Second)
	got := s.Range("p", "q", t0, end, 15*time.Second)
	testutil.Eq(t, len(got), 1)
	have := map[int64]float64{}
	for _, p := range got[0].Points {
		testutil.Require(t, p.V != nil, "nil value")
		have[p.T] = *p.V
	}
	last := t0.Add(19 * 30 * time.Second).Unix() // last point before the pause
	for ts := t0.Unix(); ts <= end.Unix(); ts += 15 {
		v, ok := have[ts]
		switch {
		case ts <= last || ts >= t0.Add(20*time.Minute).Unix():
			testutil.Require(t, ok, "missing grid point at ", ts-t0.Unix())
			want := float64((ts - t0.Unix()) / 30) // the latest point at or before ts
			testutil.Eq(t, v, want)
		case ts < last+300:
			testutil.Require(t, ok, "lookback should fill ", ts-t0.Unix())
			testutil.Eq(t, v, float64(19))
		default:
			testutil.Require(t, !ok, "expected a gap at ", ts-t0.Unix())
		}
	}
}

func TestGridMatchesPrometheus(t *testing.T) {
	e := newEnv(t)
	s := e.open(t)
	now := t0.Add(2*time.Hour + 17*time.Second)
	e.clock.Set(now)
	for i := range 300 { // irregular 23 s spacing
		at := now.Add(-time.Duration(i*23) * time.Second)
		s.Record("p", "q", at, val(map[string]string{"a": "b"}, float64(i)))
	}
	for _, step := range []time.Duration{15 * time.Second, time.Minute, 7 * time.Minute} {
		sec := int64(step / time.Second)
		end := time.Unix(now.Unix()/sec*sec, 0)
		start := end.Add(-time.Hour)
		got := s.Range("p", "q", start, end, step)
		testutil.Eq(t, len(got), 1)
		testutil.Require(t, len(got[0].Points) > 0, "no points")
		prev := int64(-1)
		for _, p := range got[0].Points {
			testutil.Require(t, p.T >= start.Unix() && p.T <= end.Unix(), "out of range: ", p.T)
			testutil.Eq(t, (p.T-start.Unix())%sec, int64(0))
			testutil.Require(t, p.T > prev, "not ascending")
			prev = p.T
		}
		// Like Prometheus: the last grid point is start + ⌊(end−start)/step⌋·step.
		testutil.Eq(t, got[0].Points[len(got[0].Points)-1].T, start.Unix()+(3600/sec)*sec)
	}
	testutil.Eq(t, len(s.Range("p", "q", t0, t0.Add(time.Hour), 0)), 0)
	testutil.Require(t, s.Range("p", "q", t0, now, 1500*time.Millisecond) == nil, "fractional step must yield nil")
}
