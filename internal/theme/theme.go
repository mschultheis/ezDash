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
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed themes/*.yaml
var builtin embed.FS

// Theme holds the validated design tokens.
type Theme struct {
	Name      string            `yaml:"name"`
	Colors    map[string]string `yaml:"colors"`
	Radius    int               `yaml:"radius"`
	Gap       int               `yaml:"gap"`
	RowHeight int               `yaml:"row_height"`
	Font      string            `yaml:"font"`
	Chart     []string          `yaml:"chart"`
}

var (
	nameRe  = regexp.MustCompile(`^[a-z0-9-]+$`)
	colorRe = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	fontRe  = regexp.MustCompile(`^[A-Za-z0-9 ,'"-]+$`)

	colorKeys = []string{"bad", "line", "muted", "ok", "page", "text", "tile", "warn"}
)

// Load reads configDir/themes/<name>.yaml, falling back to the built-in theme.
func Load(name, configDir string) (Theme, error) {
	if !nameRe.MatchString(name) || len(name) > 64 {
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
	if !nameRe.MatchString(name) || len(name) > 64 {
		return Theme{}, fmt.Errorf("invalid theme name %q", name)
	}
	data, err := builtin.ReadFile("themes/" + name + ".yaml")
	if err != nil {
		return Theme{}, fmt.Errorf("unknown theme %q", name)
	}
	return parse(name, data)
}

func parse(name string, data []byte) (Theme, error) {
	var t Theme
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
			return fmt.Errorf("missing color %q", k)
		}
		if !colorRe.MatchString(v) {
			return fmt.Errorf("color %q: %q is not #rgb or #rrggbb", k, v)
		}
	}
	if len(t.Colors) != len(colorKeys) {
		return errors.New("unknown color key")
	}
	if t.Radius < 0 || t.Radius > 32 {
		return fmt.Errorf("radius %d out of range 0-32", t.Radius)
	}
	if t.Gap < 0 || t.Gap > 32 {
		return fmt.Errorf("gap %d out of range 0-32", t.Gap)
	}
	if t.RowHeight < 40 || t.RowHeight > 200 {
		return fmt.Errorf("row_height %d out of range 40-200", t.RowHeight)
	}
	if t.Font == "" || len(t.Font) > 200 || !fontRe.MatchString(t.Font) {
		return errors.New("invalid font")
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

// CSS renders the tokens as a single deterministic :root block.
func (t Theme) CSS() string {
	var b strings.Builder
	b.WriteString(":root{")
	keys := make([]string, 0, len(t.Colors))
	for k := range t.Colors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "--ez-%s:%s;", k, t.Colors[k])
	}
	fmt.Fprintf(&b, "--ez-radius:%dpx;--ez-gap:%dpx;--ez-row:%dpx;--ez-font:%s;", t.Radius, t.Gap, t.RowHeight, t.Font)
	for i, c := range t.Chart {
		fmt.Fprintf(&b, "--ez-chart-%d:%s;", i+1, c)
	}
	b.WriteString("}")
	return b.String()
}
