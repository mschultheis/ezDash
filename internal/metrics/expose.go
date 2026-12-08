package metrics

import (
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

func formatFloat(v float64) string {
	switch {
	case math.IsInf(v, 1):
		return "+Inf"
	case math.IsInf(v, -1):
		return "-Inf"
	case math.IsNaN(v):
		return "NaN"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

var labelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
var helpEscaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`)

// writeLabels renders {a="x",b="y"} plus an optional extra pair (for le).
func writeLabels(sb *strings.Builder, names, values []string, extraName, extraValue string) {
	if len(names) == 0 && extraName == "" {
		return
	}
	sb.WriteByte('{')
	for i, n := range names {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(n + `="` + labelEscaper.Replace(values[i]) + `"`)
	}
	if extraName != "" {
		if len(names) > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(extraName + `="` + extraValue + `"`)
	}
	sb.WriteByte('}')
}

func writeHeader(sb *strings.Builder, name, help, typ string) {
	sb.WriteString("# HELP " + name + " " + helpEscaper.Replace(help) + "\n")
	sb.WriteString("# TYPE " + name + " " + typ + "\n")
}

func writeSample(sb *strings.Builder, name string, names, values []string, extraName, extraValue string, v float64) {
	sb.WriteString(name)
	writeLabels(sb, names, values, extraName, extraValue)
	sb.WriteByte(' ')
	sb.WriteString(formatFloat(v))
	sb.WriteByte('\n')
}

func (c *CounterVec) writeTo(sb *strings.Builder) { writeSimple(sb, &c.vec, "counter") }
func (g *GaugeVec) writeTo(sb *strings.Builder)   { writeSimple(sb, &g.vec, "gauge") }

func writeSimple(sb *strings.Builder, v *vec, typ string) {
	v.mu.Lock()
	ss := v.sorted()
	v.mu.Unlock()
	writeHeader(sb, v.name, v.help, typ)
	for _, s := range ss {
		writeSample(sb, v.name, v.labels, s.lvs, "", "", s.val)
	}
}

func (g *gaugeFunc) writeTo(sb *strings.Builder) {
	writeHeader(sb, g.name, g.help, "gauge")
	writeSample(sb, g.name, nil, nil, "", "", g.fn())
}

func (h *HistogramVec) writeTo(sb *strings.Builder) {
	h.mu.Lock()
	ss := h.sorted()
	h.mu.Unlock()
	writeHeader(sb, h.name, h.help, "histogram")
	for _, s := range ss {
		var cum uint64
		for i, b := range h.buckets {
			cum += s.counts[i]
			writeSample(sb, h.name+"_bucket", h.labels, s.lvs, "le", formatFloat(b), float64(cum))
		}
		writeSample(sb, h.name+"_bucket", h.labels, s.lvs, "le", "+Inf", float64(s.count))
		writeSample(sb, h.name+"_sum", h.labels, s.lvs, "", "", s.sum)
		writeSample(sb, h.name+"_count", h.labels, s.lvs, "", "", float64(s.count))
	}
}

// WriteText renders all families in Prometheus text format, sorted by name.
func (r *Registry) WriteText(w io.Writer) error {
	r.mu.Lock()
	names := make([]string, 0, len(r.families))
	for n := range r.families {
		names = append(names, n)
	}
	fams := make(map[string]family, len(r.families))
	for n, f := range r.families {
		fams[n] = f
	}
	r.mu.Unlock()
	sort.Strings(names)

	var sb strings.Builder
	for _, n := range names {
		fams[n].writeTo(&sb)
	}
	_, err := io.WriteString(w, sb.String())
	return err
}

// Handler serves the registry in Prometheus text format.
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_ = r.WriteText(w)
	})
}
