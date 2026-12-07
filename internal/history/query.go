package history

import (
	"sort"
	"time"

	"github.com/mschultheis/ezdash/internal/source"
)

// minLookback matches Prometheus' default lookback delta.
const minLookback = 5 * time.Minute

// Range returns all series recorded for (src, query) on the grid
// t = start + k·step (k ≥ 0, t ≤ end), in whole seconds, matching
// Prometheus' query_range grid for the same start, end and step. The value
// at t is the mean of the points in (t−step, t]; if there are none, the
// latest point in (t−lookback, t] with lookback = max(5m, Resolution);
// otherwise the grid point is omitted. Series without any grid value are
// omitted. Labels are fresh non-nil maps; points are ascending. A step that
// is not a positive whole number of seconds, or end before start, yields nil.
func (s *Store) Range(src, query string, start, end time.Time, step time.Duration) []source.Series {
	stepSec := int64(step / time.Second)
	if stepSec <= 0 || step%time.Second != 0 || end.Before(start) {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.byQuery[queryKey(src, query)]
	if len(list) == 0 {
		return nil
	}
	lookback := int64(max(minLookback, s.policy.Resolution) / time.Second)
	from, to := start.Unix(), end.Unix()

	sorted := append([]*series(nil), list...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].key < sorted[j].key })
	var out []source.Series
	for _, se := range sorted {
		pts := grid(se.points, from, to, stepSec, lookback)
		if len(pts) == 0 {
			continue
		}
		labels := make(map[string]string, len(se.labels))
		for k, v := range se.labels {
			labels[k] = v
		}
		out = append(out, source.Series{Labels: labels, Points: pts})
	}
	return out
}

// grid evaluates ascending points on the grid from, from+step, ... ≤ to.
func grid(pts []pt, from, to, step, lookback int64) []source.Point {
	var out []source.Point
	// i is the first point with t > (current grid time − step).
	i := sort.Search(len(pts), func(i int) bool { return pts[i].t > from-step })
	for t := from; t <= to; t += step {
		for i < len(pts) && pts[i].t <= t-step {
			i++
		}
		sum, n := 0.0, 0
		for j := i; j < len(pts) && pts[j].t <= t; j++ {
			sum += pts[j].v
			n++
		}
		var v float64
		switch {
		case n > 0:
			v = sum / float64(n)
		case i > 0 && pts[i-1].t > t-lookback:
			v = pts[i-1].v
		default:
			continue
		}
		out = append(out, source.Point{T: t, V: &v})
	}
	return out
}
