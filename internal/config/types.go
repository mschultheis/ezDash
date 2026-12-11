// Package config loads and validates the ezDash YAML configuration.
package config

import "time"

// Config is the fully loaded and validated configuration.
type Config struct {
	Settings Settings
	Sources  map[string]SourceConfig
	Pages    []Page
	Kiosks   map[string]Kiosk
	// Warnings are non-fatal load findings (already logged), e.g. a
	// dashboard.yaml tile check in a form only kept for compatibility.
	Warnings []string
}

type Settings struct {
	Title           string
	Theme           string
	ThemeLight      string // empty: no light theme
	DefaultInterval time.Duration
	Auth            AuthConfig
	History         History
	Search          Search
	Metrics         Metrics
	Language        string // "" = auto (browser language), otherwise a UI locale
	IconStyle       string // mono (default) | brand
	Icons           IconSettings
	Discovery       Discovery
}

type SourceConfig struct {
	Name, Type, URL string
	Headers         map[string]string
	Timeout         time.Duration
	HTTP            HTTPOptions
	Script          ScriptOptions
	Token           string        // unexpanded secret reference
	BasicAuth       *BasicAuth    // http only; unexpanded references
	Login           *LoginOptions // http only; unexpanded references
	OAuth2          *OAuth2       // http and influxdb; unexpanded references
	Database        string        // influxdb only: the db query parameter
}

type Page struct {
	Name   string
	Groups []Group
}

type Group struct {
	Name      string
	ShowTitle bool
	Tiles     []Tile
}

type Tile struct {
	ID, Title, Icon, Href, Widget string
	Size                          Size
	Check                         *Check
	Values                        []Binding
	Sparkline                     bool
	Series                        []Binding
	Range, Interval               time.Duration
	Mobile                        *MobileOpts
	Keywords                      []string
	// Hints are error-class hints of the tile's template (meta.hints), with
	// placeholders substituted. Template is the template name ("" for plain
	// tiles). IconColor is "", mono or brand ("" = dashboard icon_style).
	Hints               map[string]string
	Template, IconColor string
	// Discovered is the source object of a discovered tile (nil for tiles
	// from dashboard.yaml); Stale marks one whose provider has failed for
	// longer than discovery.stale_after.
	Discovered *ObjectRef
	Stale      bool
	// Description is a one-line description; only discovered tiles have
	// one (dashboard.yaml has no description key).
	Description string
}

type Size struct{ W, H int }

// Binding ties a query on a source to a displayed value. Below=true means the
// thresholds apply when the value falls below them.
type Binding struct {
	Label, Source, Query, Unit string
	Decimals                   *int
	Warn, Crit, Max            *float64
	Below                      bool
}

// Check is a tile's status check; exactly one field is set. Docker is a
// container name, Kubernetes "<namespace>/<service>": both read the health
// the discovery providers poll (spec §6.6) instead of probing the service.
type Check struct {
	HTTP       string `yaml:"http"`
	TCP        string `yaml:"tcp"`
	Docker     string `yaml:"docker"`
	Kubernetes string `yaml:"kubernetes"`
}
