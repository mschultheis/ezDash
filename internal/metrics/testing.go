package metrics

import "strings"

// Value returns the current value of a metric on Default, for tests: the
// series value for counters and gauges, the observation count for histograms
// and the evaluated function for GaugeFunc. Unknown metrics or series are 0.
func Value(name string, lvs ...string) float64 { return Default.Value(name, lvs...) }

// Value is like the package-level Value for registry r.
func (r *Registry) Value(name string, lvs ...string) float64 {
	r.mu.Lock()
	f := r.families[name]
	r.mu.Unlock()
	var v *vec
	hist := false
	switch m := f.(type) {
	case *CounterVec:
		v = &m.vec
	case *GaugeVec:
		v = &m.vec
	case *HistogramVec:
		v, hist = &m.vec, true
	case *gaugeFunc:
		return m.fn()
	default:
		return 0
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	s, ok := v.series[strings.Join(lvs, "\xff")]
	if !ok {
		return 0
	}
	if hist {
		return float64(s.count)
	}
	return s.val
}
