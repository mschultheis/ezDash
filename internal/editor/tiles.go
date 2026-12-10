package editor

import (
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Pos addresses a tile slot in dashboard.yaml: pages[Page].groups[Group]
// .tiles[Index] (0-based). Index -1 means the end of the group.
type Pos struct{ Page, Group, Index int }

// tileRef locates a tile in the node tree.
type tileRef struct {
	group    *yaml.Node // group mapping
	tilesKey *yaml.Node
	seq      *yaml.Node // tiles sequence
	idx      int
	pos      Pos
}

func (r tileRef) item() *yaml.Node { return r.seq.Content[r.idx] }

// seqOf returns the sequence value of key in mapping m, or nil.
func seqOf(m *yaml.Node, key string) *yaml.Node {
	_, v, _ := mapLookup(m, key)
	if v == nil || v.Kind != yaml.SequenceNode {
		return nil
	}
	return v
}

// tileID mirrors config.loadDashboard: an explicit id, else p<P>-g<G>-t<T>.
func tileID(item *yaml.Node, pos Pos) string {
	if _, v, _ := mapLookup(item, "id"); v != nil && v.Kind == yaml.ScalarNode &&
		v.ShortTag() != "!!null" && v.Value != "" {
		return v.Value
	}
	return fmt.Sprintf("p%d-g%d-t%d", pos.Page, pos.Group, pos.Index)
}

func findTile(top *yaml.Node, id string) (tileRef, bool) {
	pages := seqOf(top, "pages")
	if pages == nil {
		return tileRef{}, false
	}
	for pi, page := range pages.Content {
		groups := seqOf(page, "groups")
		if groups == nil {
			continue
		}
		for gi, g := range groups.Content {
			k, tiles, _ := mapLookup(g, "tiles")
			if tiles == nil || tiles.Kind != yaml.SequenceNode {
				continue
			}
			for ti, item := range tiles.Content {
				pos := Pos{pi, gi, ti}
				if tileID(item, pos) == id {
					return tileRef{group: g, tilesKey: k, seq: tiles, idx: ti, pos: pos}, true
				}
			}
		}
	}
	return tileRef{}, false
}

// groupAt returns the group mapping at page/group.
func groupAt(top *yaml.Node, page, group int) (*yaml.Node, error) {
	pages := seqOf(top, "pages")
	if pages == nil || page < 0 || page >= len(pages.Content) {
		return nil, fmt.Errorf("page %d: %w", page, ErrPosition)
	}
	groups := seqOf(pages.Content[page], "groups")
	if groups == nil || group < 0 || group >= len(groups.Content) {
		return nil, fmt.Errorf("page %d group %d: %w", page, group, ErrPosition)
	}
	g := groups.Content[group]
	if g.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("page %d group %d: not a mapping", page, group)
	}
	return g, nil
}

// slot resolves at to a group and an index within 0..len(tiles).
func slot(top *yaml.Node, at Pos) (*yaml.Node, int, error) {
	g, err := groupAt(top, at.Page, at.Group)
	if err != nil {
		return nil, 0, err
	}
	n := 0
	if s := seqOf(g, "tiles"); s != nil {
		n = len(s.Content)
	}
	idx := at.Index
	if idx == -1 {
		idx = n
	}
	if idx < 0 || idx > n {
		return nil, 0, fmt.Errorf("index %d: %w", at.Index, ErrPosition)
	}
	return g, idx, nil
}

// insertNode inserts n into the tiles of group g at idx, creating the list if
// needed.
func insertNode(g *yaml.Node, idx int, n *yaml.Node) {
	_, v, i := mapLookup(g, "tiles")
	switch {
	case v == nil:
		g.Content = append(g.Content, scalarNode("tiles"),
			&yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{n}})
	case v.Kind == yaml.SequenceNode:
		v.Content = slices.Insert(v.Content, idx, n)
		if len(v.Content) == 1 {
			v.Style &^= yaml.FlowStyle
		}
	default:
		g.Content[i+1] = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{n},
			HeadComment: v.HeadComment, LineComment: v.LineComment, FootComment: v.FootComment}
	}
}

// The text helpers below return (nil, nil) when the structure rules out a
// block splice (flow list, flow parent, no list yet): the caller then
// re-encodes the whole document. Layout they cannot handle in a block
// list is ErrUnsafeEdit.

// insertLines splices item lines (indented for column srcCol) into the
// block tiles list of group g at idx.
func insertLines(d *textDoc, g *yaml.Node, idx int, ls []string, srcCol int) ([]byte, error) {
	s := seqOf(g, "tiles")
	if s == nil || s.Style&yaml.FlowStyle != 0 || len(s.Content) == 0 {
		return nil, nil
	}
	if idx < len(s.Content) {
		line, col, ok := d.dashOf(s.Content[idx])
		if !ok {
			return nil, ErrUnsafeEdit
		}
		at := d.headStart(line, col)
		return d.splice(at, at, reindent(ls, col-srcCol)), nil
	}
	_, end, col, ok := d.itemBlock(s.Content[len(s.Content)-1])
	if !ok {
		return nil, ErrUnsafeEdit
	}
	end = d.footEnd(end, col)
	return d.splice(end, end, reindent(ls, col-srcCol)), nil
}

// removeText removes the tile at r from the text. A list that becomes empty
// is written as "tiles: []".
func removeText(d *textDoc, r tileRef) ([]byte, error) {
	if r.seq.Style&yaml.FlowStyle != 0 {
		return nil, nil
	}
	if len(r.seq.Content) == 1 {
		start, end, col, prefix, ok := d.entryBlock(r.tilesKey, r.seq)
		if !ok {
			return nil, nil // flow parent
		}
		ls, err := entryLines(r.tilesKey, &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle}, prefix, col)
		if err != nil {
			return nil, err
		}
		return d.splice(start, end, ls), nil
	}
	start, end, col, ok := d.itemBlock(r.item())
	if !ok {
		return nil, ErrUnsafeEdit
	}
	start, end = d.ownedRange(start, end, col)
	return d.splice(start, tidyEnd(d, start, end, r.idx == 0), nil), nil
}

// tidyEnd swallows one blank line after a removed block if the removal would
// otherwise leave two blank lines in a row or a blank line at the start of
// the list.
func tidyEnd(d *textDoc, start, end int, first bool) int {
	if end < len(d.lines) && isBlank(d.lines[end]) && (first || start > 0 && isBlank(d.lines[start-1])) {
		return end + 1
	}
	return end
}

// GetTile returns the tile with id and its position.
func GetTile(doc []byte, id string) (map[string]any, Pos, error) {
	p, err := parseDoc(doc)
	if err != nil {
		return nil, Pos{}, err
	}
	r, ok := findTile(p.top, id)
	if !ok {
		return nil, Pos{}, fmt.Errorf("tile %q: %w", id, ErrNotFound)
	}
	m, err := decodeMap(r.item())
	if err != nil {
		return nil, Pos{}, fmt.Errorf("tile %q: %w", id, err)
	}
	return m, r.pos, nil
}

// errTileAnchors refuses edits of tiles that take part in anchors/aliases.
var errTileAnchors = unsafeError{"tile uses YAML anchors/aliases; edit the file directly"}

// findForEdit parses doc and finds the tile with id, refusing tiles that
// use anchors, aliases or merge keys.
func findForEdit(doc []byte, id string) (*parsedDoc, tileRef, error) {
	p, err := parseDoc(doc)
	if err != nil {
		return nil, tileRef{}, err
	}
	r, ok := findTile(p.top, id)
	if !ok {
		return nil, tileRef{}, fmt.Errorf("tile %q: %w", id, ErrNotFound)
	}
	if usesAnchors(r.item()) {
		return nil, tileRef{}, errTileAnchors
	}
	return p, r, nil
}

// PutTile replaces the tile with id by tile (JSON values), merging it into
// the existing node: kept keys keep order and comments, missing keys are
// removed, new keys appended. Only the tile's block changes; an unchanged
// tile returns doc as is.
func PutTile(doc []byte, id string, tile map[string]any) ([]byte, error) {
	p, r, err := findForEdit(doc, id)
	if err != nil {
		return nil, err
	}
	nt := normalizeMap(tile)
	if sameValue(r.item(), nt) {
		return doc, nil
	}
	var out []byte
	if r.seq.Style&yaml.FlowStyle == 0 {
		start, end, col, ok := p.text.itemBlock(r.item())
		if !ok {
			return nil, ErrUnsafeEdit
		}
		n := merge(r.item(), nt)
		r.seq.Content[r.idx] = n
		ls, err := itemLines(n, p.text.lines[start][:col], col)
		if err != nil {
			return nil, err
		}
		out = p.text.splice(start, end, ls)
	} else {
		r.seq.Content[r.idx] = merge(r.item(), nt)
	}
	return p.finish(out)
}

// InsertTile inserts tile at position at (Index -1 = end of the group).
func InsertTile(doc []byte, at Pos, tile map[string]any) ([]byte, error) {
	p, err := parseDoc(doc)
	if err != nil {
		return nil, err
	}
	g, idx, err := slot(p.top, at)
	if err != nil {
		return nil, err
	}
	n := toNode(normalizeMap(tile))
	ls, err := itemLines(n, "", 0)
	if err != nil {
		return nil, err
	}
	out, err := insertLines(p.text, g, idx, ls, 0)
	if err != nil {
		return nil, err
	}
	insertNode(g, idx, n)
	return p.finish(out)
}

// AppendTileNamed appends tile to the end of the group named group on the
// page named page ("" = the first page). A missing page is added at the end
// of pages and a missing group at the end of the page (with show_title),
// the placement rule of discovered tiles (spec §6.2): pinning a discovered
// tile puts it where discovery placed it.
func AppendTileNamed(doc []byte, page, group string, tile map[string]any) ([]byte, error) {
	if group == "" {
		return nil, fmt.Errorf("group name required: %w", ErrPosition)
	}
	p, err := parseDoc(doc)
	if err != nil {
		return nil, err
	}
	pages := seqOf(p.top, "pages")
	pi := -1
	if pages != nil {
		for i, pg := range pages.Content {
			if page == "" || nameOf(pg) == page {
				pi = i
				break
			}
		}
	}
	if pi >= 0 {
		if groups := seqOf(pages.Content[pi], "groups"); groups != nil {
			for gi, g := range groups.Content {
				if nameOf(g) == group {
					return InsertTile(doc, Pos{pi, gi, -1}, tile)
				}
			}
		}
	}
	// A new group (and page): structural change, the document is
	// re-encoded (comments are kept by the encoder).
	if p.top == nil || p.commentsOnly {
		return nil, fmt.Errorf("dashboard.yaml has no pages: %w", ErrPosition)
	}
	g := toNode(map[string]any{"name": group, "show_title": true, "tiles": []any{normalizeMap(tile)}})
	switch {
	case pi >= 0:
		pg := pages.Content[pi]
		if groups := seqOf(pg, "groups"); groups != nil {
			groups.Content = append(groups.Content, g)
			groups.Style &^= yaml.FlowStyle
		} else {
			setKey(pg, "groups", &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{g}})
		}
	default:
		if page == "" {
			page = "Discovered"
		}
		pg := toNode(map[string]any{"name": page})
		pg.Content = append(pg.Content, scalarNode("groups"),
			&yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{g}})
		if pages != nil {
			pages.Content = append(pages.Content, pg)
			pages.Style &^= yaml.FlowStyle
		} else {
			setKey(p.top, "pages", &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{pg}})
		}
	}
	return p.finish(nil)
}

// nameOf is the scalar name: of a page or group mapping.
func nameOf(m *yaml.Node) string {
	if _, v, _ := mapLookup(m, "name"); v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}

// setKey sets key of mapping m to v, replacing a value of another kind.
func setKey(m *yaml.Node, key string, v *yaml.Node) {
	if _, _, i := mapLookup(m, key); i >= 0 {
		m.Content[i+1] = v
		return
	}
	m.Content = append(m.Content, scalarNode(key), v)
}

// DeleteTile removes the tile with id together with its own comments.
func DeleteTile(doc []byte, id string) ([]byte, error) {
	p, r, err := findForEdit(doc, id)
	if err != nil {
		return nil, err
	}
	out, err := removeText(p.text, r)
	if err != nil {
		return nil, err
	}
	removeNode(r)
	return p.finish(out)
}

func removeNode(r tileRef) {
	r.seq.Content = slices.Delete(r.seq.Content, r.idx, r.idx+1)
	if len(r.seq.Content) == 0 {
		r.seq.Style |= yaml.FlowStyle
	}
}

// MoveTile moves the tile with id to position to; to.Index refers to the
// list after the tile was taken out. The block moves unchanged, including
// its comments.
func MoveTile(doc []byte, id string, to Pos) ([]byte, error) {
	p, r, err := findForEdit(doc, id)
	if err != nil {
		return nil, err
	}
	item := r.item()
	out, textErr := moveText(p.text, r, to)
	removeNode(r)
	g, idx, err := slot(p.top, to)
	if err != nil {
		return nil, err
	}
	if g == r.group && idx == r.idx {
		return doc, nil
	}
	if textErr != nil {
		return nil, textErr
	}
	insertNode(g, idx, item)
	return p.finish(out)
}

// moveText cuts the owned block of r and pastes it at to.
func moveText(d *textDoc, r tileRef, to Pos) ([]byte, error) {
	if r.seq.Style&yaml.FlowStyle != 0 {
		return nil, nil
	}
	start, end, col, ok := d.itemBlock(r.item())
	if !ok {
		return nil, ErrUnsafeEdit
	}
	start, end = d.ownedRange(start, end, col)
	block := slices.Clone(d.lines[start:end])
	if line, _, _ := d.dashOf(r.item()); line >= start {
		block[line-start] = strings.Repeat(" ", col) + block[line-start][col:]
	}
	removed, err := removeText(d, r)
	if err != nil || removed == nil {
		return nil, err
	}
	q, err := parseDoc(removed)
	if err != nil {
		return nil, ErrUnsafeEdit
	}
	qg, qidx, err := slot(q.top, to)
	if err != nil {
		return nil, nil // reported by the tree pass
	}
	return insertLines(q.text, qg, qidx, block, col)
}
