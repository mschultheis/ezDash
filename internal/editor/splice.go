package editor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// This file implements comment-preserving edits of YAML documents. An edit
// changes the yaml.v3 node tree and, where possible, replaces only the text
// block of the changed node ("splice"); all other bytes stay identical. A
// block starts at the node's line (the "- " line of a sequence item, the key
// line of a mapping entry) and ends before the first following line that is
// neither blank nor a pure comment and is indented no deeper than the owner
// (the column of the "-" or the key); trailing blank and comment lines do not
// belong to the block. When no block splice is possible (flow collections,
// missing keys, unusual layout) or the spliced text does not decode to the
// edited tree, the whole document is re-encoded from the tree instead:
// comments survive, formatting is normalised.

// ErrPosition is returned for tile positions outside the dashboard.
var ErrPosition = errors.New("position out of range")

// textDoc is a document split into lines.
type textDoc struct {
	raw     []string // lines including their line ending
	lines   []string // lines without line ending
	eol     string   // line ending for new lines
	finalNL bool     // whether the document ends with a line break
}

func newTextDoc(b []byte) *textDoc {
	s := string(b)
	d := &textDoc{eol: "\n", finalNL: strings.HasSuffix(s, "\n")}
	d.raw = strings.SplitAfter(s, "\n")
	if d.raw[len(d.raw)-1] == "" {
		d.raw = d.raw[:len(d.raw)-1]
	}
	for _, r := range d.raw {
		d.lines = append(d.lines, strings.TrimSuffix(strings.TrimSuffix(r, "\n"), "\r"))
	}
	if len(d.raw) > 0 && strings.HasSuffix(d.raw[0], "\r\n") {
		d.eol = "\r\n"
	}
	return d
}

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

func isBlank(l string) bool { return strings.TrimLeft(l, " \t") == "" }

func isComment(l string) bool { return strings.HasPrefix(strings.TrimLeft(l, " \t"), "#") }

// blockRange returns the block [start, end) that starts at line start and is
// owned by column col. The block extends at least to line minLast (inclusive).
func (d *textDoc) blockRange(start, col, minLast int) (int, int) {
	end := len(d.lines)
	for j := max(start, minLast) + 1; j < len(d.lines); j++ {
		l := d.lines[j]
		if isBlank(l) || isComment(l) {
			continue
		}
		if indentOf(l) <= col {
			end = j
			break
		}
	}
	for end > start+1 && end-1 > minLast && (isBlank(d.lines[end-1]) || isComment(d.lines[end-1])) {
		end--
	}
	return start, end
}

// ownedRange widens a block [start, end) owned by col for removal: comment
// lines directly above at the owner's column (its head comment) and comment
// lines directly below that are indented deeper than col (its foot comment).
func (d *textDoc) ownedRange(start, end, col int) (int, int) {
	for start > 0 && isComment(d.lines[start-1]) && indentOf(d.lines[start-1]) == col {
		start--
	}
	return start, d.footEnd(end, col)
}

// footEnd extends end over the comment lines directly below that are
// indented deeper than col.
func (d *textDoc) footEnd(end, col int) int {
	for end < len(d.lines) && isComment(d.lines[end]) && indentOf(d.lines[end]) > col {
		end++
	}
	return end
}

// headStart returns the first line of the head comment above line start.
func (d *textDoc) headStart(start, col int) int {
	s, _ := d.ownedRange(start, start, col)
	return s
}

// splice replaces lines [start, end) with repl (lines without endings).
// Lines outside the range keep their bytes; a document without a final line
// break keeps that property.
func (d *textDoc) splice(start, end int, repl []string) []byte {
	var sb strings.Builder
	for _, r := range d.raw[:start] {
		sb.WriteString(r)
	}
	if start > 0 && start == len(d.raw) && len(repl) > 0 && !strings.HasSuffix(d.raw[start-1], "\n") {
		sb.WriteString(d.eol)
	}
	for _, r := range repl {
		sb.WriteString(r)
		sb.WriteString(d.eol)
	}
	for _, r := range d.raw[end:] {
		sb.WriteString(r)
	}
	out := sb.String()
	if !d.finalNL {
		out = strings.TrimSuffix(strings.TrimSuffix(out, "\n"), "\r")
	}
	return []byte(out)
}

// linePrefix returns the text of line l before the 1-based column c if it
// consists only of spaces and "-" (sequence indicators).
func (d *textDoc) linePrefix(l, c int) (string, bool) {
	if l < 0 || l >= len(d.lines) || c < 1 {
		return "", false
	}
	r := []rune(d.lines[l])
	if c-1 > len(r) {
		return "", false
	}
	p := string(r[:c-1])
	return p, strings.Trim(p, " -") == ""
}

// dashOf returns the line and column of the "-" of block sequence item n.
func (d *textDoc) dashOf(n *yaml.Node) (line, col int, ok bool) {
	p, ok := d.linePrefix(n.Line-1, n.Column)
	t := strings.TrimRight(p, " ")
	if !ok || !strings.HasSuffix(t, "-") {
		return 0, 0, false
	}
	return n.Line - 1, len(t) - 1, true
}

// itemBlock returns the block of block sequence item n.
func (d *textDoc) itemBlock(n *yaml.Node) (start, end, col int, ok bool) {
	line, col, ok := d.dashOf(n)
	if !ok {
		return 0, 0, 0, false
	}
	start, end = d.blockRange(line, col, d.lastLine(n))
	return start, end, col, true
}

// entryBlock returns the block of the mapping entry k: v and the text before
// the key on its line.
func (d *textDoc) entryBlock(k, v *yaml.Node) (start, end, col int, prefix string, ok bool) {
	prefix, ok = d.linePrefix(k.Line-1, k.Column)
	if !ok {
		return 0, 0, 0, "", false
	}
	col = k.Column - 1
	start, end = d.blockRange(k.Line-1, col, max(d.lastLine(k), d.lastLine(v)))
	return start, end, col, prefix, true
}

// lastLine returns the last line (0-based) of n's text as far as it can be
// determined: block scalars by their indented content, flow collections and
// quoted scalars by their closing character.
func (d *textDoc) lastLine(n *yaml.Node) int {
	last := n.Line - 1
	switch {
	case n.Kind == yaml.ScalarNode && n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		last = max(last, d.blockScalarEnd(n.Line-1, n.Value))
	case n.Kind == yaml.ScalarNode && n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0,
		n.Kind != yaml.ScalarNode && n.Style&yaml.FlowStyle != 0:
		if l, ok := d.closeLine(n.Line-1, n.Column-1); ok {
			last = max(last, l)
		}
	}
	for _, c := range n.Content {
		last = max(last, d.lastLine(c))
	}
	return last
}

// blockScalarEnd returns the last non-blank content line of the block scalar
// whose indicator is on line l.
func (d *textDoc) blockScalarEnd(l int, value string) int {
	if strings.TrimSpace(value) == "" {
		return l
	}
	last, ind := l, -1
	for j := l + 1; j < len(d.lines); j++ {
		if isBlank(d.lines[j]) {
			continue
		}
		if ind < 0 {
			ind = indentOf(d.lines[j])
		}
		if indentOf(d.lines[j]) < ind {
			break
		}
		last = j
	}
	return last
}

// closeLine returns the line of the character closing the flow collection or
// quoted scalar that opens at line l, rune column c.
func (d *textDoc) closeLine(l, c int) (int, bool) {
	if l < 0 || l >= len(d.lines) {
		return 0, false
	}
	r := []rune(d.lines[l])
	if c < 0 || c >= len(r) || !strings.ContainsRune("{[\"'", r[c]) {
		return 0, false
	}
	depth, quote := 0, rune(0)
	prev := ' ' // last non-space rune outside quotes
	for ; l < len(d.lines); l, c = l+1, 0 {
		r = []rune(d.lines[l])
		for i := c; i < len(r); i++ {
			ch := r[i]
			switch {
			case quote == '"' && ch == '\\':
				i++
			case quote == '\'' && ch == '\'' && i+1 < len(r) && r[i+1] == '\'':
				i++
			case quote != 0 && ch == quote:
				quote = 0
				if depth == 0 {
					return l, true
				}
			case quote != 0:
			case ch == '#' && (i == 0 || r[i-1] == ' ' || r[i-1] == '\t'):
				i = len(r)
			case (ch == '"' || ch == '\'') && strings.ContainsRune("{[,: ", prev):
				quote = ch
			case ch == '{' || ch == '[':
				depth++
			case ch == '}' || ch == ']':
				depth--
				if depth == 0 {
					return l, true
				}
			}
			if ch != ' ' && ch != '\t' && quote == 0 {
				prev = ch
			}
		}
		if quote == 0 {
			prev = ' '
		}
	}
	return 0, false
}

// encodeLines encodes n with indent 2 and returns its lines.
func encodeLines(n *yaml.Node) ([]string, error) {
	var buf bytes.Buffer
	e := yaml.NewEncoder(&buf)
	e.SetIndent(2)
	if err := e.Encode(n); err != nil {
		return nil, err
	}
	if err := e.Close(); err != nil {
		return nil, err
	}
	s := strings.TrimSuffix(buf.String(), "\n")
	s = strings.TrimPrefix(s, "---\n")
	return strings.Split(s, "\n"), nil
}

// indentLines prefixes the first line with prefix and the others with col
// spaces.
func indentLines(ls []string, prefix string, col int) []string {
	pad := strings.Repeat(" ", col)
	out := make([]string, len(ls))
	for i, l := range ls {
		switch {
		case i == 0:
			out[i] = prefix + l
		case l == "":
			out[i] = ""
		default:
			out[i] = pad + l
		}
	}
	return out
}

// stripOuter returns a copy of n without the comments that lie outside its
// block: the head comment (if head) and the foot comments along the chain of
// last children.
func stripOuter(n *yaml.Node, head bool) *yaml.Node {
	c := *n
	if head {
		c.HeadComment = ""
	}
	c.FootComment = ""
	switch {
	case c.Kind == yaml.MappingNode && len(c.Content) >= 2:
		c.Content = slices.Clone(c.Content)
		k := *c.Content[len(c.Content)-2]
		k.FootComment = ""
		c.Content[len(c.Content)-2] = &k
		c.Content[len(c.Content)-1] = stripOuter(c.Content[len(c.Content)-1], false)
	case c.Kind == yaml.SequenceNode && len(c.Content) > 0:
		c.Content = slices.Clone(c.Content)
		c.Content[len(c.Content)-1] = stripOuter(c.Content[len(c.Content)-1], false)
	}
	return &c
}

// itemLines encodes n as a block sequence item at column col.
func itemLines(n *yaml.Node, prefix string, col int) ([]string, error) {
	c := stripOuter(n, true)
	if c.Kind == yaml.MappingNode && len(c.Content) > 0 {
		k := *c.Content[0]
		k.HeadComment = ""
		c.Content = slices.Clone(c.Content)
		c.Content[0] = &k
	}
	ls, err := encodeLines(&yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{c}})
	if err != nil {
		return nil, err
	}
	return indentLines(ls, prefix, col), nil
}

// entryLines encodes k: v as a block mapping entry at column col.
func entryLines(k, v *yaml.Node, prefix string, col int) ([]string, error) {
	kc := *k
	kc.HeadComment, kc.FootComment = "", ""
	ls, err := encodeLines(&yaml.Node{Kind: yaml.MappingNode, Tag: "!!map",
		Content: []*yaml.Node{&kc, stripOuter(v, false)}})
	if err != nil {
		return nil, err
	}
	return indentLines(ls, prefix, col), nil
}

// reindent shifts lines by delta columns.
func reindent(ls []string, delta int) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		switch {
		case isBlank(l):
			out[i] = ""
		case delta >= 0:
			out[i] = strings.Repeat(" ", delta) + l
		default:
			out[i] = l[min(-delta, indentOf(l)):]
		}
	}
	return out
}

// parsedDoc is a document with its node tree.
type parsedDoc struct {
	text *textDoc
	src  []byte
	// commentsOnly: the source has text but no content node.
	commentsOnly bool
	root         *yaml.Node // document node
	top          *yaml.Node // top-level mapping, nil for an empty document
}

func parseDoc(doc []byte) (*parsedDoc, error) {
	if err := checkSingleDocument("document", doc); err != nil {
		return nil, err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	if root.Kind == 0 {
		root = yaml.Node{Kind: yaml.DocumentNode}
	}
	var v any
	if err := root.Decode(&v); err != nil { // e.g. duplicate keys
		return nil, fmt.Errorf("parse: %w", err)
	}
	p := &parsedDoc{text: newTextDoc(doc), src: doc, root: &root,
		commentsOnly: len(root.Content) == 0 && len(bytes.TrimSpace(doc)) > 0}
	if len(root.Content) > 0 {
		p.top = root.Content[0]
		if p.top.Kind != yaml.MappingNode {
			return nil, errors.New("parse: top level is not a mapping")
		}
	}
	return p, nil
}

// ensureTop returns the top-level mapping, creating it if needed.
func (p *parsedDoc) ensureTop() *yaml.Node {
	if p.top == nil {
		p.top = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		p.root.Content = []*yaml.Node{p.top}
	}
	return p.top
}

// finish returns spliced if it decodes to the edited tree, else the whole
// tree re-encoded. spliced == nil means no splice was possible.
func (p *parsedDoc) finish(spliced []byte) ([]byte, error) {
	if spliced != nil {
		if p.matches(spliced) {
			return spliced, nil
		}
		return nil, ErrUnsafeEdit
	}
	if onFallback != nil {
		onFallback()
	}
	out, err := p.encodeAll()
	if err != nil {
		return nil, err
	}
	if !p.matches(out) { // yaml.v3 encoder limits, e.g. comments in flow collections
		return nil, ErrUnsafeEdit
	}
	return out, nil
}

// ErrUnsafeEdit is returned when an edit cannot be written without changing
// the meaning of other parts of the document.
var ErrUnsafeEdit = errors.New("document cannot be rewritten safely; edit the file by hand")

// unsafeError is an ErrUnsafeEdit with a specific message.
type unsafeError struct{ msg string }

func (e unsafeError) Error() string        { return e.msg }
func (e unsafeError) Is(target error) bool { return target == ErrUnsafeEdit }

// usesAnchors reports whether n or a descendant has an anchor, is an alias
// or is a merge key; such nodes cannot be edited in isolation.
func usesAnchors(n *yaml.Node) bool {
	if n.Anchor != "" || n.Kind == yaml.AliasNode || n.Kind == yaml.ScalarNode && n.ShortTag() == "!!merge" {
		return true
	}
	return slices.ContainsFunc(n.Content, usesAnchors)
}

// onFallback, if set (tests), is called whenever the whole document is
// re-encoded.
var onFallback func()

func (p *parsedDoc) matches(b []byte) bool {
	var got, want any
	if err := yaml.Unmarshal(b, &got); err != nil {
		return false
	}
	if err := p.root.Decode(&want); err != nil {
		return false
	}
	return reflect.DeepEqual(got, want)
}

// encodeAll re-encodes the whole tree in the document's line ending.
func (p *parsedDoc) encodeAll() ([]byte, error) {
	var buf bytes.Buffer
	e := yaml.NewEncoder(&buf)
	e.SetIndent(2)
	if err := e.Encode(p.root); err != nil {
		return nil, err
	}
	if err := e.Close(); err != nil {
		return nil, err
	}
	s := buf.String()
	if p.commentsOnly {
		// yaml.v3 attaches the comments of a document without content to no
		// node: keep them above the new content.
		s = strings.TrimSuffix(strings.ReplaceAll(string(p.src), "\r\n", "\n"), "\n") + "\n" + s
	}
	if p.text.eol != "\n" {
		s = strings.ReplaceAll(s, "\n", p.text.eol)
	}
	if len(p.text.raw) > 0 && !p.text.finalNL {
		s = strings.TrimSuffix(s, p.text.eol)
	}
	return []byte(s), nil
}

// mapLookup returns key and value node of key in mapping m.
func mapLookup(m *yaml.Node, key string) (k, v *yaml.Node, i int) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, nil, -1
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Kind == yaml.ScalarNode && m.Content[i].Value == key {
			return m.Content[i], m.Content[i+1], i
		}
	}
	return nil, nil, -1
}

// decodeMap decodes n into a map; null becomes an empty map.
func decodeMap(n *yaml.Node) (map[string]any, error) {
	var m map[string]any
	if err := n.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

// normalize prepares a JSON value for YAML: integral numbers become int64;
// nil, "", false and empty lists or maps are dropped (ok == false), at any
// depth.
func normalize(v any) (any, bool) {
	switch x := v.(type) {
	case nil:
		return nil, false
	case string:
		return x, x != ""
	case bool:
		return x, x
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1<<53 {
			return int64(x), true
		}
		return x, true
	case float32:
		return normalize(float64(x))
	case int:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	case uint:
		return normalize(float64(x))
	case uint64:
		return normalize(float64(x))
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i, true
		}
		if f, err := x.Float64(); err == nil {
			return normalize(f)
		}
		return x.String(), true
	case map[string]string:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[k] = e
		}
		return normalize(m)
	case map[string]any:
		m := map[string]any{}
		for k, e := range x {
			if n, ok := normalize(e); ok {
				m[k] = n
			}
		}
		return m, len(m) > 0
	case []any:
		var l []any
		for _, e := range x {
			if n, ok := normalize(e); ok {
				l = append(l, n)
			}
		}
		return l, len(l) > 0
	case []string:
		l := make([]any, len(x))
		for i, e := range x {
			l[i] = e
		}
		return normalize(l)
	case []map[string]any:
		l := make([]any, len(x))
		for i, e := range x {
			l[i] = e
		}
		return normalize(l)
	}
	return v, true
}

func normalizeMap(m map[string]any) map[string]any {
	n, ok := normalize(m)
	if !ok {
		return map[string]any{}
	}
	return n.(map[string]any)
}

// canonNums converts the numbers of a decoded YAML value like normalize does,
// without dropping anything.
func canonNums(v any) any {
	switch x := v.(type) {
	case int, int64, float64:
		n, _ := normalize(x)
		return n
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[k] = canonNums(e)
		}
		return m
	case []any:
		l := make([]any, len(x))
		for i, e := range x {
			l[i] = canonNums(e)
		}
		return l
	}
	return v
}

// keyPriority orders new keys; other keys follow alphabetically.
var keyPriority = []string{"id", "title", "widget", "size", "type", "url", "label", "source", "query"}

func orderedKeys(m map[string]any) []string {
	var out, rest []string
	for _, k := range keyPriority {
		if _, ok := m[k]; ok {
			out = append(out, k)
		}
	}
	for k := range m {
		if !slices.Contains(keyPriority, k) {
			rest = append(rest, k)
		}
	}
	slices.Sort(rest)
	return append(out, rest...)
}

func scalarNode(v any) *yaml.Node {
	n := &yaml.Node{}
	if err := n.Encode(v); err != nil {
		_ = n.Encode(fmt.Sprint(v))
	}
	return n
}

// toNode builds a node for a normalized value.
func toNode(v any) *yaml.Node {
	switch x := v.(type) {
	case map[string]any:
		n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, k := range orderedKeys(x) {
			n.Content = append(n.Content, scalarNode(k), toNode(x[k]))
		}
		return n
	case []any:
		n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, e := range x {
			n.Content = append(n.Content, toNode(e))
		}
		return n
	}
	return scalarNode(v)
}

// sameValue reports whether old decodes to the normalized value v.
func sameValue(old *yaml.Node, v any) bool {
	var ov any
	if err := old.Decode(&ov); err != nil {
		return false
	}
	return reflect.DeepEqual(canonNums(ov), v)
}

// merge returns old updated to the normalized value v: unchanged nodes are
// kept as they are, mapping keys keep their order and comments, missing keys
// are removed and new keys appended.
func merge(old *yaml.Node, v any) *yaml.Node {
	if sameValue(old, v) {
		return old
	}
	switch x := v.(type) {
	case map[string]any:
		if old.Kind == yaml.MappingNode {
			c := *old
			c.Content = nil
			seen := map[string]bool{}
			for i := 0; i+1 < len(old.Content); i += 2 {
				k := old.Content[i]
				nv, ok := x[k.Value]
				if !ok || seen[k.Value] || k.Kind != yaml.ScalarNode {
					continue
				}
				seen[k.Value] = true
				c.Content = append(c.Content, k, merge(old.Content[i+1], nv))
			}
			for _, k := range orderedKeys(x) {
				if !seen[k] {
					c.Content = append(c.Content, scalarNode(k), toNode(x[k]))
				}
			}
			return &c
		}
	case []any:
		if old.Kind == yaml.SequenceNode {
			c := *old
			c.Content = nil
			for i, e := range x {
				if i < len(old.Content) {
					c.Content = append(c.Content, merge(old.Content[i], e))
				} else {
					c.Content = append(c.Content, toNode(e))
				}
			}
			return &c
		}
	}
	n := toNode(v)
	quoted := yaml.SingleQuotedStyle | yaml.DoubleQuotedStyle
	if old.Kind == yaml.ScalarNode && n.Kind == yaml.ScalarNode && old.Style&quoted != 0 &&
		old.ShortTag() == "!!str" && n.ShortTag() == "!!str" && !strings.Contains(n.Value, "\n") {
		n.Style = old.Style & quoted
	}
	n.HeadComment, n.LineComment, n.FootComment = old.HeadComment, old.LineComment, old.FootComment
	return n
}
