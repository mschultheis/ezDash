package source

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

// Trace step kinds.
const (
	StepLogin   = "login"
	StepRequest = "request"
	StepValue   = "value"
)

// Limits of a response body excerpt in a trace step.
const (
	excerptBytes = 2048
	excerptToken = 80
)

// TraceStep is one step of a "Test connection" run: a login, a request or
// a value. Every string is free of secrets (sources redact what they put
// in), Path never has a host or query string. Body is set only for format
// and no_value errors: the start of the answer, redacted, long strings
// shortened.
type TraceStep struct {
	Kind        string `json:"kind"`
	Method      string `json:"method,omitempty"`
	Path        string `json:"path,omitempty"`
	Status      int    `json:"status,omitempty"`
	DurationMs  int64  `json:"duration_ms"`
	ContentType string `json:"content_type,omitempty"`
	Label       string `json:"label,omitempty"`
	Result      string `json:"result,omitempty"`
	ErrorClass  string `json:"error_class,omitempty"`
	Error       string `json:"error,omitempty"`
	Body        string `json:"body,omitempty"`
}

// Trace collects the steps of one test run. It is safe for concurrent use;
// the zero value is ready.
type Trace struct {
	mu    sync.Mutex
	Steps []TraceStep

	// bodies are excerpts of successful answers by a source-chosen key,
	// attached to their step only if a no_value error follows.
	bodies map[string]keptBody
}

type keptBody struct {
	step    int
	excerpt string
}

type traceKey struct{}

// WithTrace returns ctx carrying t: sources record their steps in it.
func WithTrace(ctx context.Context, t *Trace) context.Context {
	return context.WithValue(ctx, traceKey{}, t)
}

// TraceFrom returns the trace of ctx, or nil.
func TraceFrom(ctx context.Context) *Trace {
	t, _ := ctx.Value(traceKey{}).(*Trace)
	return t
}

// Add appends s and returns its index (-1 on a nil Trace).
func (t *Trace) Add(s TraceStep) int {
	if t == nil {
		return -1
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Steps = append(t.Steps, s)
	return len(t.Steps) - 1
}

// Snapshot returns a copy of the steps recorded so far.
func (t *Trace) Snapshot() []TraceStep {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]TraceStep(nil), t.Steps...)
}

// KeepBody remembers the (already redacted) excerpt of step i's answer
// under key, for UseBody.
func (t *Trace) KeepBody(key string, i int, excerpt string) {
	if t == nil || i < 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.bodies == nil {
		t.bodies = map[string]keptBody{}
	}
	t.bodies[key] = keptBody{step: i, excerpt: excerpt}
}

// UseBody attaches the excerpt kept under key to its step (a value read
// from that answer failed with no_value).
func (t *Trace) UseBody(key string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if b, ok := t.bodies[key]; ok && b.step < len(t.Steps) {
		t.Steps[b.step].Body = b.excerpt
	}
}

// longQuoted matches a JSON string with more than excerptToken characters;
// longRun a run of more than excerptToken characters without space, quote
// or tag delimiter (tokens, base64, minified scripts).
var (
	longQuoted = regexp.MustCompile(`"(?:[^"\\\n]|\\.){81,}"`)
	longRun    = regexp.MustCompile(`[^\s"'<>]{81,}`)
)

// Excerpt returns the start of an answer for a trace step: redact is
// applied to the whole body first (so a secret at the cut is never left
// half), then the text is cut to 2 KB, strings longer than 80 characters
// are shortened with "…" and control characters other than newline and tab
// are replaced.
func Excerpt(body []byte, redact func(string) string) string {
	s := redact(strings.ToValidUTF8(string(body), "�"))
	cut := len(s) > excerptBytes
	if cut {
		n := excerptBytes
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		s = s[:n]
	}
	s = longQuoted.ReplaceAllStringFunc(s, func(q string) string {
		return `"` + shorten(q[1:len(q)-1]) + `"`
	})
	s = longRun.ReplaceAllStringFunc(s, shorten)
	s = StripControl(s, true)
	if cut {
		s += "…"
	}
	return s
}

// shorten keeps the first excerptToken characters of s.
func shorten(s string) string {
	i, n := 0, 0
	for i < len(s) && n < excerptToken {
		_, w := utf8.DecodeRuneInString(s[i:])
		i += w
		n++
	}
	if i >= len(s) {
		return s
	}
	return s[:i] + "…"
}

// StripControl replaces control characters (C0, DEL, C1) with U+FFFD, so a
// service's answer cannot inject terminal escapes into CLI output.
// keepLines keeps newline and tab.
func StripControl(s string, keepLines bool) string {
	return strings.Map(func(r rune) rune {
		if keepLines && (r == '\n' || r == '\t') {
			return r
		}
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			return '\uFFFD'
		}
		return r
	}, s)
}
