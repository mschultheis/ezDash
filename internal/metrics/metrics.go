// Package metrics is a small stdlib-only metrics registry with Prometheus
// text exposition (format version 0.0.4).
package metrics

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// DurationBuckets are the default histogram buckets (seconds) for latencies.
var DurationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30}

// Default is the process-wide registry.
var Default = NewRegistry()

var (
	nameRe  = regexp.MustCompile(`^[a-zA-Z_:][a-zA-Z0-9_:]*$`)
	labelRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
)

// family is one registered metric family able to render itself.
type family interface {
	familyName() string
	writeTo(sb *strings.Builder)
}

// Registry holds metric families by unique name.
type Registry struct {
	mu       sync.Mutex
	families map[string]family
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{families: map[string]family{}}
}

func (r *Registry) register(f family) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := f.familyName()
	if _, dup := r.families[n]; dup {
		panic(fmt.Sprintf("metrics: duplicate metric name %q", n))
	}
	r.families[n] = f
}

func validate(name string, labels []string) {
	if !nameRe.MatchString(name) {
		panic(fmt.Sprintf("metrics: invalid metric name %q", name))
	}
	for _, l := range labels {
		if !labelRe.MatchString(l) || strings.HasPrefix(l, "__") {
			panic(fmt.Sprintf("metrics: invalid label name %q on %q", l, name))
		}
	}
}

// series is one labelled value (or histogram state).
type series struct {
	lvs    []string
	val    float64
	counts []uint64 // histogram: cumulative-free per-bucket counts, len(buckets)
	sum    float64
	count  uint64
}

// vec is the shared storage for all vector types.
type vec struct {
	name, help string
	labels     []string
	mu         sync.Mutex
	series     map[string]*series
}

func newVec(name, help string, labels []string) vec {
	validate(name, labels)
	return vec{name: name, help: help, labels: append([]string(nil), labels...), series: map[string]*series{}}
}

func (v *vec) familyName() string { return v.name }

// get returns the series for lvs, creating it; caller must hold v.mu.
func (v *vec) get(lvs []string, init func(*series)) *series {
	if len(lvs) != len(v.labels) {
		panic(fmt.Sprintf("metrics: %s expects %d label values, got %d", v.name, len(v.labels), len(lvs)))
	}
	k := strings.Join(lvs, "\xff")
	s, ok := v.series[k]
	if !ok {
		s = &series{lvs: append([]string(nil), lvs...)}
		if init != nil {
			init(s)
		}
		v.series[k] = s
	}
	return s
}

// Delete drops the series with exactly these label values.
func (v *vec) Delete(lvs ...string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.series, strings.Join(lvs, "\xff"))
}

// RetainFirst drops every series whose first label value is not in keep. It
// is a no-op for a vec without labels.
func (v *vec) RetainFirst(keep map[string]bool) {
	if len(v.labels) == 0 {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for k, s := range v.series {
		if len(s.lvs) == 0 || !keep[s.lvs[0]] {
			delete(v.series, k)
		}
	}
}

// sorted returns a snapshot of the series ordered by label values; caller must
// hold v.mu.
func (v *vec) sorted() []series {
	out := make([]series, 0, len(v.series))
	for _, s := range v.series {
		c := *s
		c.counts = append([]uint64(nil), s.counts...)
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].lvs, out[j].lvs
		for x := range a {
			if a[x] != b[x] {
				return a[x] < b[x]
			}
		}
		return false
	})
	return out
}

// CounterVec is a labelled monotonically increasing counter.
type CounterVec struct{ vec }

// Counter registers a counter family.
func (r *Registry) Counter(name, help string, labels ...string) *CounterVec {
	c := &CounterVec{newVec(name, help, labels)}
	r.register(c)
	return c
}

// Add adds v to the series (v should be non-negative).
func (c *CounterVec) Add(v float64, lvs ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.get(lvs, nil).val += v
}

// Inc adds 1 to the series.
func (c *CounterVec) Inc(lvs ...string) { c.Add(1, lvs...) }

// GaugeVec is a labelled gauge.
type GaugeVec struct{ vec }

// Gauge registers a gauge family.
func (r *Registry) Gauge(name, help string, labels ...string) *GaugeVec {
	g := &GaugeVec{newVec(name, help, labels)}
	r.register(g)
	return g
}

// Set sets the series value.
func (g *GaugeVec) Set(v float64, lvs ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.get(lvs, nil).val = v
}

// gaugeFunc is an unlabelled gauge evaluated at scrape time.
type gaugeFunc struct {
	name, help string
	fn         func() float64
}

func (g *gaugeFunc) familyName() string { return g.name }

// GaugeFunc registers a gauge whose value is computed at scrape time.
func (r *Registry) GaugeFunc(name, help string, fn func() float64) {
	validate(name, nil)
	r.register(&gaugeFunc{name: name, help: help, fn: fn})
}

// HistogramVec is a labelled histogram with fixed upper bounds.
type HistogramVec struct {
	vec
	buckets []float64
}

// Histogram registers a histogram family. buckets must be sorted ascending.
func (r *Registry) Histogram(name, help string, buckets []float64, labels ...string) *HistogramVec {
	h := &HistogramVec{vec: newVec(name, help, labels), buckets: append([]float64(nil), buckets...)}
	if !sort.Float64sAreSorted(h.buckets) {
		panic(fmt.Sprintf("metrics: buckets of %q must be sorted", name))
	}
	for _, l := range labels {
		if l == "le" {
			panic(fmt.Sprintf("metrics: label \"le\" reserved on %q", name))
		}
	}
	r.register(h)
	return h
}

// Observe records one observation.
func (h *HistogramVec) Observe(v float64, lvs ...string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.get(lvs, func(s *series) { s.counts = make([]uint64, len(h.buckets)) })
	if i := sort.SearchFloat64s(h.buckets, v); i < len(h.buckets) {
		s.counts[i]++
	}
	s.sum += v
	s.count++
}
