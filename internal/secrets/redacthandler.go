package secrets

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
)

// NewRedactHandler wraps next so that the message and every string, error,
// fmt.Stringer and other value attribute (groups recursively) is passed
// through Redact with the values returned by values, plus their
// percent-encoded forms (url.QueryEscape and url.PathEscape), because URLs in
// errors are re-encoded. values is called for every record, so secrets that
// become known later (${file:...}) are covered, also for attributes added with
// With.
func NewRedactHandler(next slog.Handler, values func() []string) slog.Handler {
	return &redactHandler{next: next, values: values}
}

// op is one WithAttrs or WithGroup call, replayed on every record so
// attributes are redacted with the values known at log time.
type op struct {
	group string
	attrs []slog.Attr
}

type redactHandler struct {
	next   slog.Handler
	values func() []string
	ops    []op
}

func (h *redactHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.next.Enabled(ctx, l)
}

func (h *redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	return h.with(op{attrs: append([]slog.Attr(nil), attrs...)})
}

func (h *redactHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return h.with(op{group: name})
}

func (h *redactHandler) with(o op) *redactHandler {
	ops := make([]op, len(h.ops)+1)
	copy(ops, h.ops)
	ops[len(h.ops)] = o
	return &redactHandler{next: h.next, values: h.values, ops: ops}
}

func (h *redactHandler) Handle(ctx context.Context, r slog.Record) error {
	red := newRedactor(h.values())
	next := h.next
	for _, o := range h.ops {
		if o.group != "" {
			next = next.WithGroup(o.group)
			continue
		}
		next = next.WithAttrs(red.attrs(o.attrs))
	}
	nr := slog.NewRecord(r.Time, r.Level, red.str(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		nr.AddAttrs(red.attr(a))
		return true
	})
	return next.Handle(ctx, nr)
}

// redactor applies Redact with a fixed secret list.
type redactor struct{ secrets []string }

func newRedactor(vals []string) redactor {
	out := make([]string, 0, len(vals)*3)
	for _, v := range vals {
		if v == "" {
			continue
		}
		out = append(out, v)
		if q := url.QueryEscape(v); q != v {
			out = append(out, q)
		}
		if p := url.PathEscape(v); p != v {
			out = append(out, p)
		}
	}
	return redactor{secrets: out}
}

func (r redactor) str(s string) string { return Redact(s, r.secrets...) }

func (r redactor) attrs(in []slog.Attr) []slog.Attr {
	out := make([]slog.Attr, len(in))
	for i, a := range in {
		out[i] = r.attr(a)
	}
	return out
}

func (r redactor) attr(a slog.Attr) slog.Attr {
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return slog.String(a.Key, r.str(v.String()))
	case slog.KindGroup:
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(r.attrs(v.Group())...)}
	case slog.KindAny:
		x := v.Any()
		var text string
		switch t := x.(type) {
		case error:
			text = t.Error()
		case fmt.Stringer:
			text = t.String()
		default:
			text = fmt.Sprintf("%+v", x)
		}
		if red := r.str(text); red != text {
			return slog.String(a.Key, red)
		}
		return slog.Attr{Key: a.Key, Value: v}
	}
	return slog.Attr{Key: a.Key, Value: v}
}
