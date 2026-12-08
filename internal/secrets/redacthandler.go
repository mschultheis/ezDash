package secrets

import (
	"bytes"
	"context"
	"encoding"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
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
			next = next.WithGroup(red.str(o.group))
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

// minValueLen is the shortest value ProcessValues returns; shorter ones would
// mangle ordinary text.
const minValueLen = 4

// ProcessValues returns every EZDASH_SECRET_* environment value and every
// secret expanded so far by a FromEnv Resolver, each at least 4 bytes long.
func ProcessValues() []string {
	var out []string
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(k, "EZDASH_SECRET_") && len(v) >= minValueLen {
			out = append(out, v)
		}
	}
	for _, v := range ProcessSeen() {
		if len(v) >= minValueLen {
			out = append(out, v)
		}
	}
	return out
}

// RedactAll is Redact for values plus their escaped forms: percent-encoded
// (query and path), Go-quoted (also ASCII-only) and JSON-escaped, as they show
// up in URLs, %q error texts and JSON.
func RedactAll(msg string, values []string) string {
	return newRedactor(values).str(msg)
}

func variants(v string) []string {
	out := []string{v, url.QueryEscape(v), url.PathEscape(v)}
	for _, q := range []string{strconv.Quote(v), strconv.QuoteToASCII(v)} {
		out = append(out, q[1:len(q)-1])
	}
	out = append(out, byteQuote(v))
	for _, esc := range []bool{false, true} {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(esc)
		if enc.Encode(v) == nil {
			j := strings.TrimSuffix(b.String(), "\n")
			out = append(out, j[1:len(j)-1])
		}
	}
	return out
}

// byteQuote escapes like time.ParseDuration's error text: \" and \\ plus
// \xNN for every byte outside printable ASCII.
func byteQuote(v string) string {
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		switch c := v[i]; {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20 || c >= 0x7f:
			fmt.Fprintf(&b, `\x%02x`, c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// redactor applies Redact with a fixed, longest-first secret list.
type redactor struct{ list []string }

func newRedactor(vals []string) redactor {
	seen := map[string]bool{}
	var list []string
	for _, v := range vals {
		if v == "" {
			continue
		}
		for _, x := range variants(v) {
			if x != "" && !seen[x] {
				seen[x] = true
				list = append(list, x)
			}
		}
	}
	sort.Slice(list, func(i, j int) bool { return len(list[i]) > len(list[j]) })
	return redactor{list: list}
}

func (r redactor) str(s string) string {
	for _, x := range r.list {
		s = strings.ReplaceAll(s, x, "***")
	}
	return userinfo.ReplaceAllString(s, "${1}***@")
}

func (r redactor) attrs(in []slog.Attr) []slog.Attr {
	out := make([]slog.Attr, len(in))
	for i, a := range in {
		out[i] = r.attr(a)
	}
	return out
}

func (r redactor) attr(a slog.Attr) slog.Attr {
	key := r.str(a.Key) // keys and group names can carry secrets too
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return slog.String(key, r.str(v.String()))
	case slog.KindGroup:
		return slog.Attr{Key: key, Value: slog.GroupValue(r.attrs(v.Group())...)}
	case slog.KindAny:
		for _, text := range renderings(v.Any()) {
			if red := r.str(text); red != text {
				return slog.String(key, red)
			}
		}
	}
	return slog.Attr{Key: key, Value: v}
}

// renderings returns the texts an inner handler may write for x: the text
// handler uses error, TextMarshaler, Stringer, []byte or fmt; the JSON handler
// uses error, json.Marshal or fmt. Panicking methods are skipped.
func renderings(x any) (out []string) {
	try := func(f func() (string, bool)) {
		defer func() { _ = recover() }()
		if s, ok := f(); ok {
			out = append(out, s)
		}
	}
	try(func() (string, bool) {
		if e, ok := x.(error); ok {
			return e.Error(), true
		}
		return "", false
	})
	try(func() (string, bool) {
		if m, ok := x.(encoding.TextMarshaler); ok {
			b, err := m.MarshalText()
			return string(b), err == nil
		}
		return "", false
	})
	try(func() (string, bool) {
		if s, ok := x.(fmt.Stringer); ok {
			return s.String(), true
		}
		return "", false
	})
	try(func() (string, bool) {
		if b, ok := x.([]byte); ok {
			return string(b), true
		}
		return "", false
	})
	try(func() (string, bool) {
		b, err := json.Marshal(x)
		return string(b), err == nil
	})
	try(func() (string, bool) { return fmt.Sprintf("%+v", x), true })
	return out
}
