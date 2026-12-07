package editor

import (
	"errors"
	"fmt"
	"slices"

	"gopkg.in/yaml.v3"
)

// ErrExists is returned when creating a source whose name is taken.
var ErrExists = errors.New("already exists")

// sourcesOf returns the "sources" key and mapping value of top (nil if
// absent or not a mapping).
func sourcesOf(top *yaml.Node) (k, v *yaml.Node) {
	k, v, _ = mapLookup(top, "sources")
	if v == nil || v.Kind != yaml.MappingNode {
		return k, nil
	}
	return k, v
}

// ListSources returns the source names in file order.
func ListSources(doc []byte) ([]string, error) {
	p, err := parseDoc(doc)
	if err != nil {
		return nil, err
	}
	names := []string{}
	if _, m := sourcesOf(p.top); m != nil {
		for i := 0; i+1 < len(m.Content); i += 2 {
			names = append(names, m.Content[i].Value)
		}
	}
	return names, nil
}

// GetSource returns the source called name.
func GetSource(doc []byte, name string) (map[string]any, error) {
	p, err := parseDoc(doc)
	if err != nil {
		return nil, err
	}
	_, m := sourcesOf(p.top)
	_, v, _ := mapLookup(m, name)
	if v == nil {
		return nil, fmt.Errorf("source %q: %w", name, ErrNotFound)
	}
	return decodeMap(v)
}

// errSourceAnchors refuses edits of sources that take part in
// anchors/aliases.
var errSourceAnchors = unsafeError{"source uses YAML anchors/aliases; edit the file directly"}

// PutSource replaces the source called name by src (JSON values), merging it
// into the existing node; only the source's block changes. An unchanged
// source returns doc as is.
func PutSource(doc []byte, name string, src map[string]any) ([]byte, error) {
	p, err := parseDoc(doc)
	if err != nil {
		return nil, err
	}
	_, m := sourcesOf(p.top)
	k, v, i := mapLookup(m, name)
	if v == nil {
		return nil, fmt.Errorf("source %q: %w", name, ErrNotFound)
	}
	if usesAnchors(k) || usesAnchors(v) {
		return nil, errSourceAnchors
	}
	ns := normalizeMap(src)
	if sameValue(v, ns) {
		return doc, nil
	}
	start, end, col, prefix, canSplice := p.text.entryBlock(k, v) // false: flow parent
	n := merge(v, ns)
	m.Content[i+1] = n
	var out []byte
	if canSplice && m.Style&yaml.FlowStyle == 0 {
		ls, err := entryLines(k, n, prefix, col)
		if err != nil {
			return nil, err
		}
		out = p.text.splice(start, end, ls)
	}
	return p.finish(out)
}

// CreateSource appends a new source called name; ErrExists if it exists. A
// missing "sources" mapping is created.
func CreateSource(doc []byte, name string, src map[string]any) ([]byte, error) {
	p, err := parseDoc(doc)
	if err != nil {
		return nil, err
	}
	sk, m := sourcesOf(p.top)
	if _, v, _ := mapLookup(m, name); v != nil {
		return nil, fmt.Errorf("source %q: %w", name, ErrExists)
	}
	k, v := scalarNode(name), toNode(normalizeMap(src))
	var out []byte
	if m != nil && m.Style&yaml.FlowStyle == 0 && len(m.Content) >= 2 {
		lk, lv := m.Content[len(m.Content)-2], m.Content[len(m.Content)-1]
		if _, end, col, _, ok := p.text.entryBlock(lk, lv); ok {
			ls, err := entryLines(k, v, "", 0)
			if err != nil {
				return nil, err
			}
			end = p.text.footEnd(end, col)
			out = p.text.splice(end, end, reindent(ls, col))
		}
	}
	switch {
	case m != nil:
		if len(m.Content) == 0 {
			m.Style &^= yaml.FlowStyle
		}
		m.Content = append(m.Content, k, v)
	case sk != nil: // null or other non-mapping value
		_, old, i := mapLookup(p.top, "sources")
		p.top.Content[i+1] = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{k, v},
			HeadComment: old.HeadComment, LineComment: old.LineComment, FootComment: old.FootComment}
	default:
		top := p.ensureTop()
		top.Content = append(top.Content, scalarNode("sources"),
			&yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{k, v}})
	}
	return p.finish(out)
}

// DeleteSource removes the source called name together with its own
// comments. Removing the last source leaves "sources: {}".
func DeleteSource(doc []byte, name string) ([]byte, error) {
	p, err := parseDoc(doc)
	if err != nil {
		return nil, err
	}
	sk, m := sourcesOf(p.top)
	k, v, i := mapLookup(m, name)
	if v == nil {
		return nil, fmt.Errorf("source %q: %w", name, ErrNotFound)
	}
	if usesAnchors(k) || usesAnchors(v) {
		return nil, errSourceAnchors
	}
	var out []byte
	if len(m.Content) == 2 {
		if start, end, col, prefix, ok := p.text.entryBlock(sk, m); ok {
			ls, err := entryLines(sk, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle}, prefix, col)
			if err != nil {
				return nil, err
			}
			out = p.text.splice(start, end, ls)
		}
	} else if start, end, col, _, ok := p.text.entryBlock(k, v); ok && m.Style&yaml.FlowStyle == 0 {
		start, end = p.text.ownedRange(start, end, col)
		out = p.text.splice(start, tidyEnd(p.text, start, end, i == 0), nil)
	}
	m.Content = slices.Delete(m.Content, i, i+2)
	if len(m.Content) == 0 {
		m.Style |= yaml.FlowStyle
	}
	return p.finish(out)
}
