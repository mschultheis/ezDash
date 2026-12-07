package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGraphiteCSS(t *testing.T) {
	th, err := Load("graphite", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	css := th.CSS()
	for _, w := range []string{":root{", "--ez-page:#16171a", "--ez-bad:#f07a6a", "--ez-radius:8px", "--ez-gap:8px", "--ez-row:74px", "--ez-chart-1:#7aa7ff", "--ez-chart-6:#5fc9d6", "--ez-font:Inter,"} {
		if !strings.Contains(css, w) {
			t.Errorf("CSS missing %q: %s", w, css)
		}
	}
	if css != th.CSS() || strings.Count(css, ":root") != 1 {
		t.Error("CSS not deterministic/single block")
	}
}

func writeTheme(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "themes", name+".yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

const base = `name: graphite
colors: {page: "%s", tile: "#000", line: "#111", text: "#fff", muted: "#888", ok: "#0f0", warn: "#ff0", bad: "#f00"}
radius: 4
gap: 6
row_height: 80
font: Arial, sans-serif
chart: ["#123456"]
`

func body(color string) string { return strings.Replace(base, "%s", color, 1) }

func TestUserThemeOverrides(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "graphite", body("#abcdef"))
	th, err := Load("graphite", dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(th.CSS(), "--ez-page:#abcdef") || !strings.Contains(th.CSS(), "--ez-radius:4px") {
		t.Errorf("user theme not used: %s", th.CSS())
	}
}

func TestRejectsBadColor(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "evil", body("red;}body{display:none"))
	if _, err := Load("evil", dir); err == nil {
		t.Fatal("expected error")
	}
}

func TestRejectsBadValues(t *testing.T) {
	cases := map[string]func(string) string{
		"radius":  func(s string) string { return strings.Replace(s, "radius: 4", "radius: 99", 1) },
		"gap":     func(s string) string { return strings.Replace(s, "gap: 6", "gap: -1", 1) },
		"row":     func(s string) string { return strings.Replace(s, "row_height: 80", "row_height: 10", 1) },
		"font":    func(s string) string { return strings.Replace(s, "Arial, sans-serif", "'a;}b{x:y'", 1) },
		"chart":   func(s string) string { return strings.Replace(s, `["#123456"]`, `["url(x)"]`, 1) },
		"empty":   func(s string) string { return strings.Replace(s, `["#123456"]`, `[]`, 1) },
		"missing": func(s string) string { return strings.Replace(s, `bad: "#f00"`, ``, 1) },
		"unknown": func(s string) string { return s + "extra: 1\n" },
	}
	for n, f := range cases {
		dir := t.TempDir()
		writeTheme(t, dir, "t", f(body("#fff")))
		if _, err := Load("t", dir); err == nil {
			t.Errorf("%s: expected error", n)
		}
	}
}

func TestRejectsBadName(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.yaml"), []byte(body("#fff")), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"../x", "a/b", "", "Up", "a.b"} {
		if _, err := Load(n, dir); err == nil {
			t.Errorf("name %q accepted", n)
		}
	}
}

func TestUnknownTheme(t *testing.T) {
	_, err := Load("nope", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("got %v", err)
	}
}

func TestBuiltinIgnoresOverride(t *testing.T) {
	th, err := Builtin("graphite")
	if err != nil {
		t.Fatal(err)
	}
	if th.Colors["page"] != "#16171a" {
		t.Fatalf("page = %q", th.Colors["page"])
	}
	if _, err := Builtin("nope"); err == nil {
		t.Fatal("want error for unknown builtin")
	}
}
