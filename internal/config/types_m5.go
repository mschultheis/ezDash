package config

import (
	"errors"
	"time"

	"gopkg.in/yaml.v3"
)

// themeSpec is the `theme:` setting: a name, or {dark, light}.
type themeSpec struct {
	Dark, Light string
	Pair        bool // written as a mapping
}

func (t *themeSpec) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Tag != "!!str" {
			return errors.New("theme must be a string or {dark, light}")
		}
		t.Dark = n.Value
		return nil
	case yaml.MappingNode:
		var m struct {
			Dark  string `yaml:"dark"`
			Light string `yaml:"light"`
		}
		if err := n.Decode(&m); err != nil { // unknown keys are caught below
			return err
		}
		for i := 0; i < len(n.Content); i += 2 {
			if k := n.Content[i].Value; k != "dark" && k != "light" {
				return errors.New("theme: unknown field " + k)
			}
		}
		*t = themeSpec{Dark: m.Dark, Light: m.Light, Pair: true}
		return nil
	}
	return errors.New("theme must be a string or {dark, light}")
}

// MobileOpts overrides a tile's size on the phone grid (6 tracks). W=0 means
// automatic; Hide drops the tile from the compact layout.
type MobileOpts struct {
	W, H int
	Hide bool
}

// Kiosk is a wall-display profile served at /kiosk/<Name>.
type Kiosk struct {
	Name            string
	Pages           []string // page names in display order
	Interval, Pause time.Duration
	DetailTimeout   time.Duration
	Rows            int // 0: derived from the screen height
}

// Search is the web-search fallback of the dashboard search.
type Search struct{ URL string }

type rawMobile struct {
	Size  string         `yaml:"size"`
	Hide  bool           `yaml:"hide"`
	Extra map[string]any `yaml:",inline"` // unknown keys, reported with the tile path
}

type rawKiosk struct {
	Pages         []string `yaml:"pages"`
	Interval      string   `yaml:"interval"`
	Pause         string   `yaml:"pause"`
	DetailTimeout string   `yaml:"detail_timeout"`
	Rows          int      `yaml:"rows"`
}

type rawSearch struct {
	URL string `yaml:"url"`
}

// Metrics is the validated metrics section of ezdash.yaml.
type Metrics struct {
	// Disabled switches /metrics off (404 on every listener).
	Disabled bool
	// Public serves /metrics on the main listener without sign-in even when
	// auth is configured.
	Public bool
}

type rawMetrics struct {
	Enabled *bool `yaml:"enabled"`
	Public  bool  `yaml:"public"`
}

func loadMetrics(r rawMetrics, s *Settings) {
	s.Metrics = Metrics{Disabled: r.Enabled != nil && !*r.Enabled, Public: r.Public}
}
