package editor

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/commented.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// splitLines splits b into lines without line endings.
func splitLines(b []byte) []string {
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// mustParse fails the test unless b is valid YAML; returns the decoded value.
func mustParse(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	if err := yaml.Unmarshal(b, &v); err != nil {
		t.Fatalf("output does not parse: %v\n%s", err, b)
	}
	return v
}

// jsonNorm round-trips v through JSON so that values read back from YAML
// (int) compare equal to values coming from JSON (float64).
func jsonNorm(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func assertSameJSON(t *testing.T, got, want any) {
	t.Helper()
	g, w := jsonNorm(t, got), jsonNorm(t, want)
	if !reflect.DeepEqual(g, w) {
		gb, _ := json.Marshal(g)
		wb, _ := json.Marshal(w)
		t.Fatalf("got  %s\nwant %s", gb, wb)
	}
}

func TestBlockRangeExcludesTrailingComments(t *testing.T) {
	d := newTextDoc([]byte("a:\n  - x: 1\n    y: 2\n    # foot\n\n  - x: 3\n"))
	start, end := d.blockRange(1, 2, 1)
	if start != 1 || end != 3 {
		t.Fatalf("range = [%d,%d), want [1,3)", start, end)
	}
}

func TestBlockRangeKeepsMinimumEnd(t *testing.T) {
	// The last line of a block scalar looks like a comment but is content.
	d := newTextDoc([]byte("- q: |\n    x\n    # y\n- q: z\n"))
	if _, end := d.blockRange(0, 0, 2); end != 3 {
		t.Fatalf("end = %d, want 3", end)
	}
}

func TestTextDocKeepsBytesOutsideSplice(t *testing.T) {
	in := "a: 1\r\nb: 2\nc: 3"
	d := newTextDoc([]byte(in))
	if d.eol != "\r\n" {
		t.Fatalf("eol = %q", d.eol)
	}
	got := string(d.splice(1, 2, []string{"b: 5"}))
	if got != "a: 1\r\nb: 5\r\nc: 3" {
		t.Fatalf("got %q", got)
	}
	got = string(d.splice(3, 3, []string{"d: 4"}))
	if got != "a: 1\r\nb: 2\nc: 3\r\nd: 4" {
		t.Fatalf("append: got %q", got)
	}
}

func TestRejectedSpliceIsAnError(t *testing.T) {
	p, err := parseDoc([]byte("a: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.finish([]byte("a: 2\n")); !errors.Is(err, ErrUnsafeEdit) {
		t.Fatalf("err = %v", err)
	}
}

func TestMultiDocumentRefused(t *testing.T) {
	doc := []byte("pages: []\n---\nsources: {}\n")
	if _, _, err := GetTile(doc, "x"); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("GetTile: err = %v", err)
	}
	if _, err := InsertTile(doc, Pos{0, 0, 0}, map[string]any{"title": "x"}); err == nil {
		t.Fatal("InsertTile accepted multi-doc")
	}
	if _, err := ListSources(doc); err == nil {
		t.Fatal("ListSources accepted multi-doc")
	}
}
