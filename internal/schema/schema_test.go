package schema

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
	"gopkg.in/yaml.v3"
)

func TestSchemaFilesUpToDate(t *testing.T) {
	for _, n := range []string{"ezdash", "sources", "dashboard"} {
		s, ok := File(n)
		testutil.Require(t, ok, n)
		testutil.Eq(t, s["$schema"], "https://json-schema.org/draft/2020-12/schema")
		testutil.Eq(t, s["$id"], "https://ezdash.dev/schema/"+n+".schema.json")
		want, ok := FileJSON(n)
		testutil.Require(t, ok, n)
		got, err := os.ReadFile(filepath.Join("..", "..", "schema", n+".schema.json"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("schema/%s.schema.json is stale; run: go run ./cmd/ezdash schema -out schema", n)
		}
	}
	_, ok := File("nope")
	testutil.Eq(t, ok, false)
}

func loadYAML(t *testing.T, path string) any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if doc == nil {
		doc = map[string]any{}
	}
	return doc
}

func TestExamplesValidate(t *testing.T) {
	var files []string
	for _, g := range []string{"../../examples/config/*.yaml", "../../examples/dev/*.yaml", "../config/testdata/valid/*.yaml"} {
		m, err := filepath.Glob(g)
		if err != nil {
			t.Fatal(err)
		}
		testutil.Require(t, len(m) > 0, g)
		files = append(files, m...)
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".yaml")
		s, ok := File(name)
		testutil.Require(t, ok, f)
		if errs := Validate(s, loadYAML(t, f)); len(errs) > 0 {
			t.Errorf("%s: %v", f, errs)
		}
	}
}

func doc(t *testing.T, y string) any {
	t.Helper()
	var d any
	if err := yaml.Unmarshal([]byte(y), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSchemaRejects(t *testing.T) {
	tile := func(body string) string {
		return "pages:\n- groups:\n  - tiles:\n    - widget: link\n" + body
	}
	cases := []struct{ file, yaml, want string }{
		{"dashboard", tile("      foo: 1\n"), `pages[0].groups[0].tiles[0]: unknown property "foo"`},
		{"dashboard", tile("      size: 9x1\n"), `pages[0].groups[0].tiles[0].size:`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - widget: chart\n", `pages[0].groups[0].tiles[0].widget:`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - title: x\n", `missing required property "widget"`},
		{"dashboard", tile("      interval: soon\n"), `.interval:`},
		{"dashboard", tile("      href: javascript:alert(1)\n"), `.href:`},
		{"sources", "sources:\n  vm:\n    url: http://x\n", `sources.vm:`},
		{"sources", "sources:\n  vm:\n    type: prometheus\n", `sources.vm: missing required property "url"`},
		{"sources", "sources:\n  vm:\n    type: influx\n    url: http://x\n", `sources.vm`},
		{"ezdash", "auth:\n  mode: login\n", `auth.mode:`},
		{"ezdash", "auth:\n  public_view: 1\n", `auth.public_view:`},
	}
	for _, c := range cases {
		s, _ := File(c.file)
		errs := Validate(s, doc(t, c.yaml))
		if !strings.Contains(strings.Join(errs, "\n"), c.want) {
			t.Errorf("%s %q: want error containing %q, got %v", c.file, c.yaml, c.want, errs)
		}
	}
}

func TestSecretMarked(t *testing.T) {
	src, ok := Source("prometheus")
	testutil.Require(t, ok)
	h := src["properties"].(map[string]any)["headers"].(map[string]any)
	testutil.Eq(t, h["x-ezdash-secret-keys"], `(?i)authorization|token|key|secret|pass|cookie|auth`)
	regexp.MustCompile(h["x-ezdash-secret-keys"].(string))

	s, _ := File("ezdash")
	ph := s["properties"].(map[string]any)["auth"].(map[string]any)["properties"].(map[string]any)["login"].(map[string]any)["properties"].(map[string]any)["password_hash"].(map[string]any)
	testutil.Eq(t, ph["x-ezdash-secret"], true)
	testutil.Eq(t, SourceTypes(), []string{"prometheus"})
	_, ok = Source("nope")
	testutil.Eq(t, ok, false)
}

func TestTileWidgetsAndLabels(t *testing.T) {
	props := Tile()["properties"].(map[string]any)
	for name, want := range map[string]string{"title": "Titel", "size": "Größe", "widget": "Widget-Typ",
		"interval": "Intervall", "range": "Zeitraum", "href": "Link", "icon": "Icon"} {
		testutil.Eq(t, props[name].(map[string]any)["x-ezdash-label"], want)
	}
	testutil.Eq(t, props["series"].(map[string]any)["x-ezdash-widgets"], []any{"timeseries"})
	testutil.Eq(t, props["sparkline"].(map[string]any)["x-ezdash-widgets"], []any{"stat"})
	_, has := props["title"].(map[string]any)["x-ezdash-widgets"]
	testutil.Eq(t, has, false)
}

func TestValidateKeywords(t *testing.T) {
	s := map[string]any{
		"type": "object", "required": []any{"n"},
		"properties": map[string]any{
			"n": map[string]any{"type": "integer", "minimum": 1, "maximum": 3},
			"e": map[string]any{"enum": []any{"a", "b"}},
			"l": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 1},
			"m": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "boolean"}},
			"r": map[string]any{"$ref": "#/$defs/x"},
			"o": map[string]any{"oneOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "number"}}},
		},
		"additionalProperties": false,
		"$defs":                map[string]any{"x": map[string]any{"type": "string", "pattern": "^a+$"}},
	}
	ok := map[string]any{"n": 2, "e": "a", "l": []any{"x"}, "m": map[string]any{"k": true}, "r": "aa", "o": 1.5}
	testutil.Eq(t, len(Validate(s, ok)), 0)
	bad := map[string]any{"n": 4, "e": "c", "l": []any{1, 2}, "m": map[string]any{"k": 1}, "r": "b", "o": true, "z": 1}
	out := strings.Join(Validate(s, bad), "\n")
	for _, w := range []string{"n:", "e:", "l[0]:", "l:", "m.k:", "r:", "o:", `unknown property "z"`} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in\n%s", w, out)
		}
	}
	testutil.Require(t, len(Validate(s, map[string]any{})) == 1)
	testutil.Require(t, len(Validate(s, "x")) == 1)
	testutil.Require(t, len(Validate(s, map[string]any{"n": 1.5})) == 1)
}

func TestNullIsAbsent(t *testing.T) {
	for file, y := range map[string]string{
		"sources":   "sources:\n",
		"dashboard": "pages:\n- groups:\n  - tiles:\n",
		"ezdash":    "auth:\n",
	} {
		s, _ := File(file)
		testutil.Eq(t, Validate(s, doc(t, y)), []string(nil))
	}
	s, _ := File("dashboard")
	testutil.Require(t, len(Validate(s, doc(t, "pages: 3\n"))) == 1)
	// href pattern has no RE2-only syntax
	testutil.Require(t, !strings.Contains(hrefPattern, "(?"))
	s, _ = File("dashboard")
	testutil.Eq(t, len(Validate(s, doc(t, "pages:\n- groups:\n  - tiles:\n    - widget: link\n      href: HTTPS://x.y\n"))), 0)
}
