package editor

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// fixtureIDs are the tile ids of testdata/commented.yaml in file order.
var fixtureIDs = []string{"cpu", "p0-g0-t1", "p0-g0-t2", "p0-g1-t0", "p0-g1-t1", "p1-g0-t0"}

func TestGetTile(t *testing.T) {
	doc := fixture(t)
	tile, pos, err := GetTile(doc, "p0-g0-t1")
	if err != nil {
		t.Fatal(err)
	}
	if pos != (Pos{0, 0, 1}) || tile["title"] != "Load" {
		t.Fatalf("pos %+v tile %v", pos, tile)
	}
	tile, pos, err = GetTile(doc, "cpu")
	if err != nil || pos != (Pos{0, 0, 0}) || tile["title"] != "CPU" {
		t.Fatalf("cpu: %v %+v %v", err, pos, tile)
	}
	// An explicit id replaces the automatic one.
	if _, _, err := GetTile(doc, "p0-g0-t0"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("auto id of tile with explicit id: err = %v", err)
	}
	if _, pos, err := GetTile(doc, "p1-g0-t0"); err != nil || pos != (Pos{1, 0, 0}) {
		t.Fatalf("p1-g0-t0: %v %+v", err, pos)
	}
	if _, _, err := GetTile(doc, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestPutTileOnlyBlockChanges(t *testing.T) {
	doc := fixture(t)
	tile, _, err := GetTile(doc, "p0-g0-t1")
	if err != nil {
		t.Fatal(err)
	}
	tile = jsonNorm(t, tile).(map[string]any)
	tile["title"] = "Load average"
	out, err := PutTile(doc, "p0-g0-t1", tile)
	if err != nil {
		t.Fatal(err)
	}
	before, after := splitLines(doc), splitLines(out)
	// The block is lines 24..30 (1-based); line 31 is a trailing comment.
	const first, last = 24, 30
	for i := 0; i < first-1; i++ {
		if before[i] != after[i] {
			t.Fatalf("line %d changed: %q -> %q", i+1, before[i], after[i])
		}
	}
	tailB, tailA := before[last:], after[len(after)-len(before[last:]):]
	if strings.Join(tailB, "\n") != strings.Join(tailA, "\n") {
		t.Fatalf("tail changed:\n%s", out)
	}
	if !strings.Contains(string(out), "          - title: Load average\n            widget: timeseries # line chart\n") {
		t.Fatalf("block not as expected:\n%s", out)
	}
	if strings.Count(string(out), "# end of load tile") != 1 || strings.Count(string(out), "# load average over time") != 1 {
		t.Fatalf("comments duplicated or lost:\n%s", out)
	}
	got, _, err := GetTile(out, "p0-g0-t1")
	if err != nil {
		t.Fatal(err)
	}
	assertSameJSON(t, got, tile)
}

func TestPutTileUnchangedIsIdentity(t *testing.T) {
	doc := fixture(t)
	for _, id := range fixtureIDs {
		tile, _, err := GetTile(doc, id)
		if err != nil {
			t.Fatal(err)
		}
		out, err := PutTile(doc, id, jsonNorm(t, tile).(map[string]any))
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != string(doc) {
			t.Fatalf("%s: no-op put changed the document:\n%s", id, out)
		}
	}
}

func TestPutTileFlowKept(t *testing.T) {
	doc := fixture(t)
	tile, _, _ := GetTile(doc, "p0-g0-t2")
	tile = jsonNorm(t, tile).(map[string]any)
	tile["values"].([]any)[0].(map[string]any)["query"] = "up == 1"
	out, err := PutTile(doc, "p0-g0-t2", tile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "- {source: vm, query: up == 1}") {
		t.Fatalf("flow mapping not kept:\n%s", out)
	}
	if !strings.Contains(string(out), `check: {http: "http://svc/health"}`) {
		t.Fatalf("flow check not kept:\n%s", out)
	}
}

func TestPutTileByExplicitID(t *testing.T) {
	doc := fixture(t)
	tile, _, _ := GetTile(doc, "cpu")
	tile = jsonNorm(t, tile).(map[string]any)
	tile["size"] = "2x2"
	delete(tile["values"].([]any)[0].(map[string]any), "crit")
	out, err := PutTile(doc, "cpu", tile)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "            size: 2x2\n") || strings.Contains(s, "crit: 95") {
		t.Fatalf("not applied:\n%s", s)
	}
	if !strings.Contains(s, "title: CPU # shown big") || !strings.Contains(s, "warn: 80 # percent") {
		t.Fatalf("line comments lost:\n%s", s)
	}
	got, _, _ := GetTile(out, "cpu")
	assertSameJSON(t, got, tile)
}

func TestPutTileNewKeysOrder(t *testing.T) {
	doc := fixture(t)
	tile := map[string]any{"widget": "stat", "title": "Only", "icon": "cpu", "href": "https://x/",
		"values": []any{map[string]any{"query": "up", "source": "vm", "label": "L"}}}
	out, err := PutTile(doc, "p1-g0-t0", tile)
	if err != nil {
		t.Fatal(err)
	}
	want := "          - title: Only\n            widget: stat\n            values:\n" +
		"              - source: vm\n                query: up\n                label: L\n" +
		"            href: https://x/\n            icon: cpu\n"
	if !strings.Contains(string(out), want) {
		t.Fatalf("want\n%s\ngot\n%s", want, out)
	}
}

func TestPutTileOmitsEmpty(t *testing.T) {
	doc := fixture(t)
	tile := map[string]any{"title": "Only", "widget": "stat", "icon": "", "sparkline": false,
		"series": []any{}, "check": map[string]any{"http": ""},
		"values": []any{map[string]any{"source": "vm", "query": "up", "below": false, "unit": ""}}}
	out, err := PutTile(doc, "p1-g0-t0", tile)
	if err != nil {
		t.Fatal(err)
	}
	got, _, _ := GetTile(out, "p1-g0-t0")
	assertSameJSON(t, got, map[string]any{"title": "Only", "widget": "stat",
		"values": []any{map[string]any{"source": "vm", "query": "up"}}})
}

func TestIntegersStayIntegers(t *testing.T) {
	doc := fixture(t)
	tile, _, _ := GetTile(doc, "p0-g0-t1")
	tile = jsonNorm(t, tile).(map[string]any)
	b := tile["series"].([]any)[0].(map[string]any)
	b["decimals"] = 1.0
	b["warn"] = 80.5
	b["max"] = float64(100)
	out, err := PutTile(doc, "p0-g0-t1", tile)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, w := range []string{"decimals: 1\n", "warn: 80.5\n", "max: 100\n"} {
		if !strings.Contains(s, w) {
			t.Fatalf("missing %q:\n%s", w, s)
		}
	}
}

func TestInsertDeleteMove(t *testing.T) {
	doc := fixture(t)
	newTile := map[string]any{"title": "New", "widget": "stat", "id": "new"}

	t.Run("insert at end", func(t *testing.T) {
		out, err := InsertTile(doc, Pos{0, 0, -1}, newTile)
		if err != nil {
			t.Fatal(err)
		}
		if _, pos, err := GetTile(out, "new"); err != nil || pos != (Pos{0, 0, 3}) {
			t.Fatalf("%v %+v", err, pos)
		}
		s := string(out)
		want := "            check: { http: \"http://svc/health\" }\n          - id: new\n            title: New\n            widget: stat\n\n      # Network group follows\n"
		if !strings.Contains(s, want) {
			t.Fatalf("got\n%s", s)
		}
	})
	t.Run("insert at 0", func(t *testing.T) {
		out, err := InsertTile(doc, Pos{0, 1, 0}, newTile)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), "        tiles:\n        - id: new\n          title: New\n          widget: stat\n        - title: Router\n") {
			t.Fatalf("got\n%s", out)
		}
		if _, pos, _ := GetTile(out, "new"); pos != (Pos{0, 1, 0}) {
			t.Fatalf("pos %+v", pos)
		}
	})
	t.Run("insert before head comment", func(t *testing.T) {
		out, err := InsertTile(doc, Pos{0, 0, 1}, newTile)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), "          - id: new\n            title: New\n            widget: stat\n          # load average over time\n          - title: Load\n") {
			t.Fatalf("got\n%s", out)
		}
	})
	t.Run("insert into empty flow group", func(t *testing.T) {
		out, err := InsertTile(doc, Pos{0, 2, -1}, newTile)
		if err != nil {
			t.Fatal(err)
		}
		mustParse(t, out)
		if _, pos, err := GetTile(out, "new"); err != nil || pos != (Pos{0, 2, 0}) {
			t.Fatalf("%v %+v", err, pos)
		}
		for _, c := range []string{"# ezDash dashboard", "# shown big", "# Network group follows", "# trailing file comment"} {
			if !strings.Contains(string(out), c) {
				t.Fatalf("fallback lost comment %q:\n%s", c, out)
			}
		}
	})
	t.Run("insert positions out of range", func(t *testing.T) {
		for _, p := range []Pos{{0, 0, 4}, {0, 0, -2}, {0, 3, 0}, {2, 0, 0}, {-1, 0, 0}, {0, -1, 0}} {
			if _, err := InsertTile(doc, p, newTile); err == nil {
				t.Errorf("%+v: no error", p)
			}
		}
	})
	t.Run("delete last tile of group keeps next group comment", func(t *testing.T) {
		out, err := DeleteTile(doc, "p0-g0-t2")
		if err != nil {
			t.Fatal(err)
		}
		s := string(out)
		if strings.Contains(s, "Uptime") {
			t.Fatal("not deleted")
		}
		if !strings.Contains(s, "            # end of load tile\n\n      # Network group follows\n      - name: Network\n") {
			t.Fatalf("got\n%s", s)
		}
	})
	t.Run("delete takes head comment along", func(t *testing.T) {
		out, err := DeleteTile(doc, "p0-g0-t1")
		if err != nil {
			t.Fatal(err)
		}
		s := string(out)
		if strings.Contains(s, "load average over time") || strings.Contains(s, "title: Load") {
			t.Fatalf("got\n%s", s)
		}
		if !strings.Contains(s, "crit: 95\n\n          - title: Uptime\n") {
			t.Fatalf("got\n%s", s)
		}
	})
	t.Run("delete only tile", func(t *testing.T) {
		out, err := DeleteTile(doc, "p1-g0-t0")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), "      - name: Solo\n        tiles: []\n# trailing file comment\n") {
			t.Fatalf("got\n%s", out)
		}
	})
	t.Run("delete unknown", func(t *testing.T) {
		if _, err := DeleteTile(doc, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("move between groups keeps block comments", func(t *testing.T) {
		out, err := MoveTile(doc, "cpu", Pos{0, 1, 1})
		if err != nil {
			t.Fatal(err)
		}
		s := string(out)
		want := "        - title: Router\n          widget: status\n          check:\n            http: http://router/\n" +
			"        - id: cpu\n          title: CPU # shown big\n"
		if !strings.Contains(s, want) || !strings.Contains(s, "\n              warn: 80 # percent\n") {
			t.Fatalf("got\n%s", s)
		}
		if _, pos, _ := GetTile(out, "cpu"); pos != (Pos{0, 1, 1}) {
			t.Fatalf("pos %+v", pos)
		}
	})
	t.Run("move with head comment", func(t *testing.T) {
		out, err := MoveTile(doc, "p0-g0-t1", Pos{1, 0, -1})
		if err != nil {
			t.Fatal(err)
		}
		s := string(out)
		if !strings.Contains(s, "                query: up\n          # load average over time\n          - title: Load\n            widget: timeseries # line chart\n") {
			t.Fatalf("got\n%s", s)
		}
		if strings.Count(s, "load average over time") != 1 {
			t.Fatalf("comment duplicated:\n%s", s)
		}
	})
	t.Run("move within group after removal", func(t *testing.T) {
		out, err := MoveTile(doc, "cpu", Pos{0, 0, 2})
		if err != nil {
			t.Fatal(err)
		}
		if _, pos, _ := GetTile(out, "cpu"); pos != (Pos{0, 0, 2}) {
			t.Fatalf("pos %+v", pos)
		}
		if _, err := MoveTile(doc, "cpu", Pos{0, 0, 3}); err == nil {
			t.Fatal("index beyond list after removal accepted")
		}
	})
	t.Run("move into empty flow group", func(t *testing.T) {
		out, err := MoveTile(doc, "cpu", Pos{0, 2, 0})
		if err != nil {
			t.Fatal(err)
		}
		if _, pos, _ := GetTile(out, "cpu"); pos != (Pos{0, 2, 0}) {
			t.Fatalf("pos %+v", pos)
		}
		if !strings.Contains(string(out), "# shown big") {
			t.Fatalf("comment lost:\n%s", out)
		}
	})
}

func TestCRLF(t *testing.T) {
	doc := []byte(strings.ReplaceAll(string(fixture(t)), "\n", "\r\n"))
	check := func(name string, out []byte, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		s := string(out)
		if strings.Count(s, "\n") != strings.Count(s, "\r\n") {
			t.Fatalf("%s: mixed line endings:\n%q", name, s)
		}
		mustParse(t, out)
	}
	tile, _, _ := GetTile(doc, "p0-g0-t1")
	tile = jsonNorm(t, tile).(map[string]any)
	tile["title"] = "X"
	out, err := PutTile(doc, "p0-g0-t1", tile)
	check("put", out, err)
	out, err = InsertTile(doc, Pos{0, 0, -1}, map[string]any{"title": "N", "widget": "stat"})
	check("insert", out, err)
	out, err = InsertTile(doc, Pos{0, 2, 0}, map[string]any{"title": "N", "widget": "stat"})
	check("insert fallback", out, err)
	out, err = MoveTile(doc, "cpu", Pos{1, 0, 0})
	check("move", out, err)
	out, err = DeleteTile(doc, "p1-g0-t0")
	check("delete", out, err)
}

func TestNoTrailingNewline(t *testing.T) {
	doc := []byte("pages:\n  - groups:\n      - tiles:\n          - title: A\n            widget: stat")
	out, err := InsertTile(doc, Pos{0, 0, -1}, map[string]any{"title": "B", "widget": "stat"})
	if err != nil {
		t.Fatal(err)
	}
	want := "pages:\n  - groups:\n      - tiles:\n          - title: A\n            widget: stat\n          - title: B\n            widget: stat"
	if string(out) != want {
		t.Fatalf("got %q", out)
	}
	out, err = PutTile(doc, "p0-g0-t0", map[string]any{"title": "C", "widget": "stat"})
	if err != nil || !strings.HasSuffix(string(out), "title: C\n            widget: stat") {
		t.Fatalf("%v %q", err, out)
	}
}

func TestBlockScalarEndingInHashLine(t *testing.T) {
	doc := fixture(t)
	tile, _, _ := GetTile(doc, "p0-g1-t1")
	tile = jsonNorm(t, tile).(map[string]any)
	tile["title"] = "Notes 2"
	out, err := PutTile(doc, "p0-g1-t1", tile)
	if err != nil {
		t.Fatal(err)
	}
	got, _, _ := GetTile(out, "p0-g1-t1")
	assertSameJSON(t, got, tile)
	if strings.Count(string(out), "# not a comment, part of the query") != 1 {
		t.Fatalf("got\n%s", out)
	}
}

// TestSpliceProperties exercises every op at every tile position of the
// fixture: the output parses, the written tile reads back, all other tiles
// stay unchanged.
func TestSpliceProperties(t *testing.T) {
	fallbacks := 0
	onFallback = func() { fallbacks++ }
	defer func() { onFallback = nil }()
	// Only moves/inserts into the "tiles: []" group (0,2) fall back: per
	// mode, 6 tiles * 2 moves (index -1 and 0) + 2 inserts.
	defer func() {
		if want := 2 * (6*2 + 2); fallbacks != want {
			t.Errorf("fallbacks = %d, want %d", fallbacks, want)
		}
	}()
	for _, crlf := range []bool{false, true} {
		doc := fixture(t)
		if crlf {
			doc = []byte(strings.ReplaceAll(string(doc), "\n", "\r\n"))
		}
		all := map[string]any{}
		for _, id := range fixtureIDs {
			tl, _, err := GetTile(doc, id)
			if err != nil {
				t.Fatal(err)
			}
			all[id] = jsonNorm(t, tl)
		}
		groups := []struct{ p, g, n int }{{0, 0, 3}, {0, 1, 2}, {0, 2, 0}, {1, 0, 1}}
		for _, id := range fixtureIDs {
			t.Run(fmt.Sprintf("crlf=%v/%s", crlf, id), func(t *testing.T) {
				// Put with a changed and a new property.
				tl := jsonNorm(t, all[id]).(map[string]any)
				tl["title"] = "Changed: " + id
				tl["icon"] = "mdi:test"
				tl["size"] = "2x1"
				out, err := PutTile(doc, id, tl)
				if err != nil {
					t.Fatal(err)
				}
				mustParse(t, out)
				got, _, err := GetTile(out, id)
				if err != nil {
					t.Fatal(err)
				}
				assertSameJSON(t, got, tl)
				for _, o := range fixtureIDs {
					if o == id {
						continue
					}
					g, _, err := GetTile(out, o)
					if err != nil {
						t.Fatalf("%s lost: %v", o, err)
					}
					assertSameJSON(t, g, all[o])
				}

				// Delete: everything else keeps its content (in order).
				out, err = DeleteTile(doc, id)
				if err != nil {
					t.Fatal(err)
				}
				assertSameJSON(t, tilesInOrder(t, out), without(t, tilesInOrder(t, doc), all[id]))

				// Move to every position of every group.
				for _, g := range groups {
					_, from, _ := GetTile(doc, id)
					n := g.n
					if from.Page == g.p && from.Group == g.g {
						n--
					}
					for i := -1; i <= n; i++ {
						out, err := MoveTile(doc, id, Pos{g.p, g.g, i})
						if err != nil {
							t.Fatalf("move to %v/%d: %v", g, i, err)
						}
						mustParse(t, out)
						want := i
						if i == -1 {
							want = n
						}
						grp := groupTiles(t, out, g.p, g.g)
						assertSameJSON(t, grp[want], all[id])
						if len(tilesInOrder(t, out)) != len(fixtureIDs) {
							t.Fatalf("tile count changed:\n%s", out)
						}
					}
				}
			})
		}
		for _, g := range groups {
			for i := -1; i <= g.n; i++ {
				nt := map[string]any{"title": "Ins", "widget": "stat", "size": float64(2)}
				out, err := InsertTile(doc, Pos{g.p, g.g, i}, nt)
				if err != nil {
					t.Fatalf("insert %v/%d: %v", g, i, err)
				}
				want := i
				if i == -1 {
					want = g.n
				}
				assertSameJSON(t, groupTiles(t, out, g.p, g.g)[want], nt)
				if len(tilesInOrder(t, out)) != len(fixtureIDs)+1 {
					t.Fatalf("tile count wrong:\n%s", out)
				}
			}
		}
	}
}

func groupTiles(t *testing.T, doc []byte, p, g int) []any {
	t.Helper()
	v := mustParse(t, doc).(map[string]any)
	grp := v["pages"].([]any)[p].(map[string]any)["groups"].([]any)[g].(map[string]any)
	tl, _ := grp["tiles"].([]any)
	return tl
}

func tilesInOrder(t *testing.T, doc []byte) []any {
	t.Helper()
	var out []any
	v := mustParse(t, doc).(map[string]any)
	for _, p := range v["pages"].([]any) {
		for _, g := range p.(map[string]any)["groups"].([]any) {
			tl, _ := g.(map[string]any)["tiles"].([]any)
			out = append(out, tl...)
		}
	}
	return out
}

func without(t *testing.T, list []any, x any) []any {
	t.Helper()
	var out []any
	xn := jsonNorm(t, x)
	removed := false
	for _, e := range list {
		if !removed && fmt.Sprint(jsonNorm(t, e)) == fmt.Sprint(xn) {
			removed = true
			continue
		}
		out = append(out, e)
	}
	return out
}

// FuzzTileOps checks that no op panics and every successful output parses
// and contains the written tile.
func FuzzTileOps(f *testing.F) {
	f.Add(string(fixture(&testing.T{})), 1, 0)
	f.Add("pages:\n- groups:\n  - tiles:\n    - title: A\n      widget: stat\n    - {title: B}\n", 0, 1)
	f.Add("pages: [{groups: [{tiles: [{title: A}]}]}]\n", 0, 0)
	f.Add("pages:\n  - groups:\n      - tiles:\n          - title: |\n              x\n              # y\n          - title: B", 1, -1)
	f.Fuzz(func(t *testing.T, doc string, a, b int) {
		ids := []string{"p0-g0-t0", "p0-g0-t1", "cpu"}
		id := ids[(a%3+3)%3]
		tile := map[string]any{"title": "T: x", "widget": "stat", "size": 2.0, "check": map[string]any{"http": "http://h/"}}
		put := map[string]any{"title": "T: x", "widget": "stat", "size": 2.0}
		if id == "cpu" {
			put["id"] = id
		}
		if out, err := PutTile([]byte(doc), id, put); err == nil {
			got, _, err := GetTile(out, id)
			if err != nil {
				t.Fatalf("written tile not found: %v\n%s", err, out)
			}
			assertSameJSON(t, got, put)
		}
		if out, err := InsertTile([]byte(doc), Pos{0, 0, b % 3}, tile); err == nil {
			mustParse(t, out)
		}
		if out, err := MoveTile([]byte(doc), id, Pos{0, 0, b % 3}); err == nil {
			mustParse(t, out)
		}
		if out, err := DeleteTile([]byte(doc), id); err == nil {
			mustParse(t, out)
		}
	})
}

func TestPutTileFoldedScalarEndingInHashLine(t *testing.T) {
	head := "pages:\n  - groups:\n      - tiles:\n"
	tail := "          - title: B\n            widget: stat\n"
	doc := []byte(head + "          - title: A\n            widget: stat\n            values:\n              - query: >\n                  sum(x)\n                  #y\n" + tail)
	noFallback(t)
	tile, _, _ := GetTile(doc, "p0-g0-t0")
	tile = jsonNorm(t, tile).(map[string]any)
	tile["title"] = "A2"
	out, err := PutTile(doc, "p0-g0-t0", tile)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.HasPrefix(s, head+"          - title: A2\n") || !strings.HasSuffix(s, tail) {
		t.Fatalf("got\n%s", s)
	}
	got, _, _ := GetTile(out, "p0-g0-t0")
	assertSameJSON(t, got, tile)
}

func TestInsertAtEndAfterFootComment(t *testing.T) {
	doc := []byte("pages:\n  - groups:\n      - tiles:\n          - title: A\n            widget: stat\n            # foot of A\n\n      # next\n      - tiles: []\n")
	noFallback(t)
	out, err := InsertTile(doc, Pos{0, 0, -1}, map[string]any{"title": "B", "widget": "stat"})
	if err != nil {
		t.Fatal(err)
	}
	want := "pages:\n  - groups:\n      - tiles:\n          - title: A\n            widget: stat\n            # foot of A\n          - title: B\n            widget: stat\n\n      # next\n      - tiles: []\n"
	if string(out) != want {
		t.Fatalf("got\n%s", out)
	}
}

func TestTileAnchorsRefused(t *testing.T) {
	doc := []byte(`pages:
  - groups:
      - tiles:
          - title: A
            widget: stat
            values:
              - &v {source: vm, query: up}
          - title: B
            widget: stat
            values:
              - *v
          - title: C
            widget: status
            check:
              <<: {http: "http://x/"}
          - title: D
            widget: stat
`)
	for _, id := range []string{"p0-g0-t0", "p0-g0-t1", "p0-g0-t2"} {
		_, err := PutTile(doc, id, map[string]any{"title": "X", "widget": "stat"})
		if !errors.Is(err, ErrUnsafeEdit) || !strings.Contains(err.Error(), "tile uses YAML anchors/aliases; edit the file directly") {
			t.Errorf("put %s: err = %v", id, err)
		}
		if _, err := DeleteTile(doc, id); !errors.Is(err, ErrUnsafeEdit) {
			t.Errorf("delete %s: err = %v", id, err)
		}
		if _, err := MoveTile(doc, id, Pos{0, 0, -1}); !errors.Is(err, ErrUnsafeEdit) {
			t.Errorf("move %s: err = %v", id, err)
		}
	}
	if _, err := PutTile(doc, "p0-g0-t3", map[string]any{"title": "X", "widget": "stat"}); err != nil {
		t.Errorf("D: %v", err)
	}
}
