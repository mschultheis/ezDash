// Package theme loads design tokens and renders them as CSS variables.
package theme

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed themes/*.yaml
var builtin embed.FS

// Theme holds the validated design tokens.
type Theme struct {
	Version   int               `yaml:"ezdash_theme"`
	Name      string            `yaml:"name"`
	Scheme    string            `yaml:"scheme"`
	Colors    map[string]string `yaml:"colors"`
	Radius    int               `yaml:"radius"`
	Gap       int               `yaml:"gap"`
	RowHeight int               `yaml:"row_height"`
	Padding   Pad               `yaml:"padding"`
	Compact   Compact           `yaml:"compact"`
	Density   string            `yaml:"density"`
	Font      string            `yaml:"font"`
	Chart     []string          `yaml:"chart"`
}

// Pad is a horizontal/vertical padding in px.
type Pad struct {
	X int `yaml:"x"`
	Y int `yaml:"y"`
}

// Compact holds the tokens used on narrow screens.
type Compact struct {
	RowHeight int `yaml:"row_height"`
	Gap       int `yaml:"gap"`
	Padding   Pad `yaml:"padding"`
}

var (
	nameRe  = regexp.MustCompile(`^[a-z0-9-]+$`)
	colorRe = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	fontRe  = regexp.MustCompile(`^[A-Za-z0-9 ,'"-]+$`)

	colorKeys = []string{"accent", "bad", "line", "muted", "ok", "page", "text", "tile", "warn"}
)

// ValidName reports whether name is a legal theme name.
func ValidName(name string) bool { return nameRe.MatchString(name) && len(name) <= 64 }

// Load reads configDir/themes/<name>.yaml, falling back to the built-in theme.
func Load(name, configDir string) (Theme, error) {
	if !ValidName(name) {
		return Theme{}, fmt.Errorf("invalid theme name %q", name)
	}
	data, err := os.ReadFile(filepath.Join(configDir, "themes", name+".yaml"))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return Theme{}, fmt.Errorf("theme %q: %w", name, err)
		}
		return Builtin(name)
	}
	return parse(name, data)
}

// Builtin loads an embedded theme, ignoring any user override.
func Builtin(name string) (Theme, error) {
	if !ValidName(name) {
		return Theme{}, fmt.Errorf("invalid theme name %q", name)
	}
	data, err := builtin.ReadFile("themes/" + name + ".yaml")
	if err != nil {
		return Theme{}, fmt.Errorf("unknown theme %q", name)
	}
	return parse(name, data)
}

func parse(name string, data []byte) (Theme, error) {
	if err := checkVersion(data); err != nil {
		return Theme{}, fmt.Errorf("theme %q: %w", name, err)
	}
	t := Theme{
		Scheme:  "dark",
		Density: "comfortable",
		Padding: Pad{X: 12, Y: 10},
		Compact: Compact{RowHeight: 64, Gap: 6, Padding: Pad{X: 10, Y: 8}},
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil {
		return Theme{}, fmt.Errorf("theme %q: %w", name, err)
	}
	if err := t.validate(); err != nil {
		return Theme{}, fmt.Errorf("theme %q: %w", name, err)
	}
	return t, nil
}

func (t Theme) validate() error {
	for _, k := range colorKeys {
		v, ok := t.Colors[k]
		if !ok {
			return fmt.Errorf("colors.%s: missing", k)
		}
		if !colorRe.MatchString(v) {
			return fmt.Errorf("colors.%s: %q is not #rgb or #rrggbb", k, v)
		}
	}
	for k := range t.Colors {
		if !slices.Contains(colorKeys, k) {
			return fmt.Errorf("colors.%s: unknown color key", k)
		}
	}
	if t.Scheme != "dark" && t.Scheme != "light" {
		return fmt.Errorf("scheme %q must be dark or light", t.Scheme)
	}
	if t.Density != "comfortable" && t.Density != "compact" {
		return fmt.Errorf("density %q must be comfortable or compact", t.Density)
	}
	if err := inRange("radius", t.Radius, 0, 32); err != nil {
		return err
	}
	if err := inRange("gap", t.Gap, 0, 32); err != nil {
		return err
	}
	if err := inRange("row_height", t.RowHeight, 40, 200); err != nil {
		return err
	}
	for _, c := range []struct {
		key string
		v   int
		lo  int
		hi  int
	}{
		{"padding.x", t.Padding.X, 0, 32},
		{"padding.y", t.Padding.Y, 0, 32},
		{"compact.row_height", t.Compact.RowHeight, 40, 120},
		{"compact.gap", t.Compact.Gap, 0, 32},
		{"compact.padding.x", t.Compact.Padding.X, 0, 32},
		{"compact.padding.y", t.Compact.Padding.Y, 0, 32},
	} {
		if err := inRange(c.key, c.v, c.lo, c.hi); err != nil {
			return err
		}
	}
	if t.Font == "" || len(t.Font) > 200 || !fontRe.MatchString(t.Font) {
		return errors.New("font: invalid")
	}
	if len(t.Chart) < 1 || len(t.Chart) > 12 {
		return fmt.Errorf("chart needs 1-12 colors, got %d", len(t.Chart))
	}
	for i, c := range t.Chart {
		if !colorRe.MatchString(c) {
			return fmt.Errorf("chart[%d]: %q is not #rgb or #rrggbb", i, c)
		}
	}
	return nil
}

func inRange(key string, v, lo, hi int) error {
	if v < lo || v > hi {
		return fmt.Errorf("%s %d out of range %d-%d", key, v, lo, hi)
	}
	return nil
}

// CSS renders the tokens as a single deterministic :root block.
func (t Theme) CSS() string {
	var b strings.Builder
	b.WriteString(":root{")
	t.writeVars(&b)
	b.WriteString("}")
	return b.String()
}

// CSSFor renders the tokens inside a prefers-color-scheme media query.
func (t Theme) CSSFor(scheme string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "@media (prefers-color-scheme: %s){:root{", scheme)
	t.writeVars(&b)
	b.WriteString("}}")
	return b.String()
}

func (t Theme) writeVars(b *strings.Builder) {
	fmt.Fprintf(b, "color-scheme:%s;", t.Scheme)
	keys := make([]string, 0, len(t.Colors))
	for k := range t.Colors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(b, "--ez-%s:%s;", k, t.Colors[k])
	}
	row, gap, px, py := t.RowHeight, t.Gap, t.Padding.X, t.Padding.Y
	if t.Density == "compact" {
		row, gap, px, py = t.Compact.RowHeight, t.Compact.Gap, t.Compact.Padding.X, t.Compact.Padding.Y
	}
	fmt.Fprintf(b, "--ez-radius:%dpx;--ez-gap:%dpx;--ez-row:%dpx;--ez-pad-x:%dpx;--ez-pad-y:%dpx;", t.Radius, gap, row, px, py)
	fmt.Fprintf(b, "--ez-row-c:%dpx;--ez-gap-c:%dpx;--ez-pad-x-c:%dpx;--ez-pad-y-c:%dpx;", t.Compact.RowHeight, t.Compact.Gap, t.Compact.Padding.X, t.Compact.Padding.Y)
	fmt.Fprintf(b, "--ez-font:%s;", t.Font)
	for i, c := range t.Chart {
		fmt.Fprintf(b, "--ez-chart-%d:%s;", i+1, c)
	}
}
