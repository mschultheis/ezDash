// Package jsonpath implements a small path language for documents decoded
// with encoding/json. See docs/sources/jsonpath.md for the grammar.
package jsonpath

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

const (
	maxExprLen = 512
	maxMatches = 10000
)

// Match is one result of evaluating an expression.
type Match struct {
	Value  any
	Labels map[string]string
}

type stepKind int

const (
	stepField stepKind = iota
	stepIndex
	stepWildcard
	stepFilter
)

type step struct {
	kind  stepKind
	name  string  // stepField
	index int     // stepIndex
	f     *filter // stepFilter
}

type filter struct {
	path []step // relative path from @ (field/index steps only)
	op   string
	lit  any // string, float64, bool or nil
}

// Expr is a parsed expression.
type Expr struct {
	steps []step
	by    []step // relative path for the name label; nil if absent
	hasBy bool
	agg   string
}

type parser struct {
	s   string
	pos int
}

func (p *parser) errf(pos int, format string, args ...any) error {
	return fmt.Errorf("jsonpath: %s at position %d", fmt.Sprintf(format, args...), pos)
}

func (p *parser) skipSpace() {
	for p.pos < len(p.s) && p.s[p.pos] == ' ' {
		p.pos++
	}
}

func (p *parser) eof() bool { return p.pos >= len(p.s) }

func isNameChar(c byte) bool {
	return c == '_' || c == '-' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// Parse compiles an expression.
func Parse(s string) (*Expr, error) {
	if len(s) > maxExprLen {
		return nil, fmt.Errorf("jsonpath: expression longer than %d characters", maxExprLen)
	}
	p := &parser{s: s}
	if p.eof() || s[0] != '$' {
		return nil, p.errf(0, "expression must start with $")
	}
	p.pos = 1
	steps, err := p.parseSteps(true)
	if err != nil {
		return nil, err
	}
	e := &Expr{steps: steps}
	p.skipSpace()
	if strings.HasPrefix(p.s[p.pos:], "by") && (p.pos+2 >= len(p.s) || p.s[p.pos+2] == ' ' || p.s[p.pos+2] == '@') {
		p.pos += 2
		p.skipSpace()
		if p.eof() || p.s[p.pos] != '@' {
			return nil, p.errf(p.pos, "expected @ after by")
		}
		p.pos++
		rel, err := p.parseSteps(false)
		if err != nil {
			return nil, err
		}
		if !hasAnchor(steps) {
			return nil, p.errf(p.pos, "by requires a wildcard or filter")
		}
		e.by, e.hasBy = rel, true
		p.skipSpace()
	}
	if !p.eof() && p.s[p.pos] == '|' {
		if e.hasBy {
			return nil, p.errf(p.pos, "by cannot be combined with an aggregate")
		}
		p.pos++
		p.skipSpace()
		start := p.pos
		for !p.eof() && p.s[p.pos] >= 'a' && p.s[p.pos] <= 'z' {
			p.pos++
		}
		switch name := p.s[start:p.pos]; name {
		case "count", "sum", "avg", "min", "max":
			e.agg = name
		default:
			return nil, p.errf(start, "unknown aggregate")
		}
		p.skipSpace()
	}
	if !p.eof() {
		return nil, p.errf(p.pos, "unexpected input")
	}
	return e, nil
}

// Single reports whether the expression addresses exactly one location: only
// field and index steps, no wildcard, filter (slices and recursive descent are
// not supported by the language) and no aggregate. Zero matches of a single
// path mean the value is missing; zero matches of a multi-valued expression is
// an ordinary empty result.
func (e *Expr) Single() bool { return e.agg == "" && !hasAnchor(e.steps) }

func hasAnchor(steps []step) bool {
	for _, st := range steps {
		if st.kind == stepWildcard || st.kind == stepFilter {
			return true
		}
	}
	return false
}

// parseSteps parses .name, ["name"], [n] and, if full, also .*, [*] and
// [?(...)] until something else (space, | or end) follows.
func (p *parser) parseSteps(full bool) ([]step, error) {
	var steps []step
	for !p.eof() {
		switch p.s[p.pos] {
		case '.':
			p.pos++
			if !p.eof() && p.s[p.pos] == '*' {
				if !full {
					return nil, p.errf(p.pos, "wildcard not allowed here")
				}
				p.pos++
				steps = append(steps, step{kind: stepWildcard})
				continue
			}
			start := p.pos
			for !p.eof() && isNameChar(p.s[p.pos]) {
				p.pos++
			}
			if start == p.pos {
				return nil, p.errf(start, "expected field name")
			}
			steps = append(steps, step{kind: stepField, name: p.s[start:p.pos]})
		case '[':
			st, err := p.parseBracket(full)
			if err != nil {
				return nil, err
			}
			steps = append(steps, st)
		default:
			return steps, nil
		}
	}
	return steps, nil
}

func (p *parser) parseBracket(full bool) (step, error) {
	open := p.pos
	p.pos++ // [
	if p.eof() {
		return step{}, p.errf(open, "unterminated [")
	}
	var st step
	switch c := p.s[p.pos]; {
	case c == '*':
		if !full {
			return step{}, p.errf(p.pos, "wildcard not allowed here")
		}
		p.pos++
		st = step{kind: stepWildcard}
	case c == '"':
		name, err := p.parseString()
		if err != nil {
			return step{}, err
		}
		st = step{kind: stepField, name: name}
	case c == '?':
		if !full {
			return step{}, p.errf(p.pos, "filter not allowed here")
		}
		f, err := p.parseFilter()
		if err != nil {
			return step{}, err
		}
		st = step{kind: stepFilter, f: f}
	case c == '-' || (c >= '0' && c <= '9'):
		start := p.pos
		p.pos++
		for !p.eof() && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
			p.pos++
		}
		n, err := strconv.Atoi(p.s[start:p.pos])
		if err != nil {
			return step{}, p.errf(start, "invalid index")
		}
		st = step{kind: stepIndex, index: n}
	default:
		return step{}, p.errf(p.pos, "unexpected character in []")
	}
	if p.eof() || p.s[p.pos] != ']' {
		return step{}, p.errf(p.pos, "expected ]")
	}
	p.pos++
	return st, nil
}

// parseString parses a JSON string literal at p.pos.
func (p *parser) parseString() (string, error) {
	start := p.pos
	p.pos++
	for !p.eof() && p.s[p.pos] != '"' {
		if p.s[p.pos] == '\\' {
			p.pos++
		}
		p.pos++
	}
	if p.pos >= len(p.s) {
		return "", p.errf(start, "unterminated string")
	}
	p.pos++
	var out string
	if err := json.Unmarshal([]byte(p.s[start:p.pos]), &out); err != nil {
		return "", p.errf(start, "invalid string")
	}
	return out, nil
}

func (p *parser) parseFilter() (*filter, error) {
	p.pos++ // ?
	if !strings.HasPrefix(p.s[p.pos:], "(@") {
		return nil, p.errf(p.pos, "expected (@")
	}
	p.pos += 2
	rel, err := p.parseSteps(false)
	if err != nil {
		return nil, err
	}
	f := &filter{path: rel}
	p.skipSpace()
	for _, op := range []string{"==", "!=", "<=", ">=", "<", ">"} {
		if strings.HasPrefix(p.s[p.pos:], op) {
			f.op = op
			p.pos += len(op)
			break
		}
	}
	if f.op == "" {
		return nil, p.errf(p.pos, "expected comparison operator")
	}
	p.skipSpace()
	if p.eof() {
		return nil, p.errf(p.pos, "expected literal")
	}
	switch c := p.s[p.pos]; {
	case c == '"':
		f.lit, err = p.parseString()
		if err != nil {
			return nil, err
		}
	case c == '-' || (c >= '0' && c <= '9'):
		start := p.pos
		for !p.eof() && strings.IndexByte("+-.eE0123456789", p.s[p.pos]) >= 0 {
			p.pos++
		}
		n, err := strconv.ParseFloat(p.s[start:p.pos], 64)
		if err != nil || math.IsInf(n, 0) {
			return nil, p.errf(start, "invalid number")
		}
		f.lit = n
	default:
		matched := false
		for word, v := range map[string]any{"true": true, "false": false, "null": nil} {
			if strings.HasPrefix(p.s[p.pos:], word) {
				f.lit, matched = v, true
				p.pos += len(word)
				break
			}
		}
		if !matched {
			return nil, p.errf(p.pos, "invalid literal")
		}
	}
	p.skipSpace()
	if p.eof() || p.s[p.pos] != ')' {
		return nil, p.errf(p.pos, "expected )")
	}
	p.pos++
	return f, nil
}

// candidate is an intermediate result: current value, labels, and the
// anchor element of the last wildcard/filter.
type candidate struct {
	val       any
	labels    map[string]string
	anchor    any
	hasAnchor bool
}

var errTooMany = fmt.Errorf("jsonpath: too many matches")

// Eval evaluates the expression against a document decoded by encoding/json.
func (e *Expr) Eval(doc any) ([]Match, error) {
	cands := []candidate{{val: doc, labels: map[string]string{}}}
	for _, st := range e.steps {
		var next []candidate
		for _, c := range cands {
			var err error
			next, err = expand(next, c, st)
			if err != nil {
				return nil, err
			}
		}
		cands = next
	}
	if e.agg != "" {
		return []Match{{Value: aggregate(e.agg, cands), Labels: map[string]string{}}}, nil
	}
	out := make([]Match, 0, len(cands))
	for _, c := range cands {
		labels := make(map[string]string, len(c.labels))
		for k, v := range c.labels {
			labels[k] = v
		}
		if e.hasBy {
			labels = map[string]string{}
			if v, ok := walk(c.anchor, e.by); ok {
				if s, ok := labelString(v); ok {
					labels["name"] = s
				}
			}
		}
		out = append(out, Match{Value: c.val, Labels: labels})
	}
	return out, nil
}

func expand(out []candidate, c candidate, st step) ([]candidate, error) {
	add := func(n candidate) error {
		if len(out) >= maxMatches {
			return errTooMany
		}
		out = append(out, n)
		return nil
	}
	with := func(val any, label, lv string, anchor bool) candidate {
		labels := c.labels
		if label != "" {
			labels = make(map[string]string, 1)
			labels[label] = lv
		}
		n := candidate{val: val, labels: labels, anchor: c.anchor, hasAnchor: c.hasAnchor}
		if anchor {
			n.anchor, n.hasAnchor = val, true
		}
		return n
	}
	switch st.kind {
	case stepField:
		if m, ok := c.val.(map[string]any); ok {
			if v, ok := m[st.name]; ok {
				return out, add(with(v, "", "", false))
			}
		}
	case stepIndex:
		if a, ok := c.val.([]any); ok {
			i := st.index
			if i < 0 {
				i += len(a)
			}
			if i >= 0 && i < len(a) {
				return out, add(with(a[i], "", "", false))
			}
		}
	case stepWildcard, stepFilter:
		isFilter := st.kind == stepFilter
		each := func(v any, label, lv string) error {
			if isFilter {
				if !st.f.match(v) {
					return nil
				}
				label, lv = "", ""
			}
			return add(with(v, label, lv, true))
		}
		switch v := c.val.(type) {
		case []any:
			for i, x := range v {
				if err := each(x, "index", strconv.Itoa(i)); err != nil {
					return out, err
				}
			}
		case map[string]any:
			for _, k := range sortedKeys(v) {
				if err := each(v[k], "key", k); err != nil {
					return out, err
				}
			}
		}
	}
	return out, nil
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// walk follows field/index steps from v.
func walk(v any, steps []step) (any, bool) {
	for _, st := range steps {
		switch st.kind {
		case stepField:
			m, ok := v.(map[string]any)
			if !ok {
				return nil, false
			}
			if v, ok = m[st.name]; !ok {
				return nil, false
			}
		case stepIndex:
			a, ok := v.([]any)
			if !ok {
				return nil, false
			}
			i := st.index
			if i < 0 {
				i += len(a)
			}
			if i < 0 || i >= len(a) {
				return nil, false
			}
			v = a[i]
		}
	}
	return v, true
}

func (f *filter) match(el any) bool {
	v, ok := walk(el, f.path)
	if !ok {
		return false
	}
	switch lit := f.lit.(type) {
	case float64:
		n, ok := v.(float64)
		if !ok {
			return f.op == "!="
		}
		return cmpOrdered(f.op, n, lit)
	case string:
		s, ok := v.(string)
		if !ok {
			return f.op == "!="
		}
		return cmpOrdered(f.op, s, lit)
	case bool:
		b, ok := v.(bool)
		if !ok || (f.op != "==" && f.op != "!=") {
			return f.op == "!="
		}
		return (b == lit) == (f.op == "==")
	default: // null
		if f.op != "==" && f.op != "!=" {
			return false
		}
		return (v == nil) == (f.op == "==")
	}
}

func cmpOrdered[T float64 | string](op string, a, b T) bool {
	switch op {
	case "==":
		return a == b
	case "!=":
		return a != b
	case "<":
		return a < b
	case "<=":
		return a <= b
	case ">":
		return a > b
	default:
		return a >= b
	}
}

func labelString(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64), true
	case bool:
		return strconv.FormatBool(x), true
	}
	return "", false
}

func numeric(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		x = strings.TrimSpace(x)
		if x == "" || strings.Trim(x, "+-.eE0123456789") != "" {
			return 0, false // plain decimal/exponent notation only
		}
		n, err := strconv.ParseFloat(x, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return n, true
	}
	return 0, false
}

func aggregate(agg string, cands []candidate) any {
	if agg == "count" {
		return float64(len(cands))
	}
	var sum float64
	var lo, hi float64
	n := 0
	for _, c := range cands {
		x, ok := numeric(c.val)
		if !ok {
			continue
		}
		if n == 0 || x < lo {
			lo = x
		}
		if n == 0 || x > hi {
			hi = x
		}
		sum += x
		n++
	}
	if n == 0 {
		return nil
	}
	switch agg {
	case "sum", "avg":
		if math.IsInf(sum, 0) {
			return nil // overflow: not representable in JSON
		}
		if agg == "avg" {
			return sum / float64(n)
		}
		return sum
	case "min":
		return lo
	default:
		return hi
	}
}
