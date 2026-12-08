package theme

import (
	"fmt"
	"math"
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

const base = `ezdash_theme: 1
name: graphite
colors: {page: "%s", tile: "#000", line: "#111", text: "#fff", muted: "#888", ok: "#0f0", warn: "#ff0", bad: "#f00", accent: "#00f"}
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
		"missing": func(s string) string { return strings.Replace(s, `bad: "#f00", `, ``, 1) },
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

func TestThemeVersion(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"missing": {"name: x\n", `theme "x": missing ezdash_theme: 1`},
		"v2":      {"ezdash_theme: 2\nname: x\nshadow: 1\n", "unsupported ezdash_theme 2"},
	}
	for n, c := range cases {
		dir := t.TempDir()
		writeTheme(t, dir, "x", c.body)
		_, err := Load("x", dir)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", n, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), "shadow") {
			t.Errorf("%s: version must win over unknown field: %v", n, err)
		}
	}
}

func TestThemeRejects(t *testing.T) {
	cases := []struct{ name, from, to, key string }{
		{"color", `page: "#fff"`, `page: "red"`, "colors.page"},
		{"accent", `, accent: "#00f"`, ``, "colors.accent"},
		{"extra color", `accent: "#00f"`, `accent: "#00f", foo: "#fff"`, "colors.foo"},
		{"scheme", "name: graphite\n", "name: graphite\nscheme: blue\n", "scheme"},
		{"density", "radius: 4\n", "radius: 4\ndensity: tight\n", "density"},
		{"padding", "radius: 4\n", "radius: 4\npadding: {x: 40, y: 1}\n", "padding.x"},
		{"compact", "radius: 4\n", "radius: 4\ncompact: {row_height: 130}\n", "compact.row_height"},
		{"font", "Arial, sans-serif", `"x;}body{display:none"`, "font"},
		{"unknown", "radius: 4\n", "radius: 4\nshadow: 1\n", "shadow"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		b := strings.Replace(body("#fff"), c.from, c.to, 1)
		if b == body("#fff") {
			t.Fatalf("%s: replacement did not apply", c.name)
		}
		writeTheme(t, dir, "t", b)
		_, err := Load("t", dir)
		if err == nil || !strings.Contains(err.Error(), c.key) {
			t.Errorf("%s: got %v, want mention of %q", c.name, err, c.key)
		}
	}
}

func TestBuiltinThemes(t *testing.T) {
	g, err := Builtin("graphite")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"--ez-page:#16171a;", "--ez-row:74px;", "--ez-row-c:64px;", "--ez-gap-c:6px;", "--ez-accent:#7aa7ff;", "color-scheme:dark"} {
		if !strings.Contains(g.CSS(), w) {
			t.Errorf("graphite CSS missing %q: %s", w, g.CSS())
		}
	}
	d, err := Builtin("daylight")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.CSS(), "color-scheme:light") {
		t.Errorf("daylight CSS: %s", d.CSS())
	}
}

func TestCSSForMedia(t *testing.T) {
	d, _ := Builtin("daylight")
	css := d.CSSFor("light")
	if !strings.HasPrefix(css, "@media (prefers-color-scheme: light){:root{") || !strings.HasSuffix(css, "}}") {
		t.Errorf("got %s", css)
	}
}

func TestDensityCompact(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "t", strings.Replace(body("#fff"), "radius: 4\n", "radius: 4\ndensity: compact\ncompact: {row_height: 50, gap: 3, padding: {x: 2, y: 1}}\n", 1))
	th, err := Load("t", dir)
	if err != nil {
		t.Fatal(err)
	}
	css := th.CSS()
	for _, w := range []string{"--ez-row:50px;", "--ez-gap:3px;", "--ez-pad-x:2px;", "--ez-pad-y:1px;", "--ez-row-c:50px;"} {
		if !strings.Contains(css, w) {
			t.Errorf("missing %q: %s", w, css)
		}
	}
}

func lum(hex string) float64 {
	var r, g, b int
	fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b)
	f := func(v int) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*f(r) + 0.7152*f(g) + 0.0722*f(b)
}

func contrast(a, b string) float64 {
	la, lb := lum(a), lum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestDaylightContrast(t *testing.T) {
	d, err := Builtin("daylight")
	if err != nil {
		t.Fatal(err)
	}
	if c := contrast(d.Colors["text"], d.Colors["page"]); c < 7 {
		t.Errorf("text/page contrast %.2f < 7", c)
	}
	for _, k := range []string{"ok", "warn", "bad"} {
		if c := contrast(d.Colors[k], d.Colors["tile"]); c < 3 {
			t.Errorf("%s/tile contrast %.2f < 3", k, c)
		}
	}
}
