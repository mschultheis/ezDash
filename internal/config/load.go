package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
	"gopkg.in/yaml.v3"
)

const (
	maxW = 8
	maxH = 6
)

// maxStatValues is the most values a stat tile can show.
const maxStatValues = 3

var widgets = map[string]bool{"stat": true, "timeseries": true, "status": true, "link": true}
var sourceTypes = map[string]bool{"prometheus": true} // extended via init() in per-milestone files

type rawSettings struct {
	Title           string       `yaml:"title"`
	Theme           themeSpec    `yaml:"theme"`
	DefaultInterval string       `yaml:"default_interval"`
	Auth            rawAuth      `yaml:"auth"`
	History         rawHistory   `yaml:"history"`
	Search          rawSearch    `yaml:"search"`
	Metrics         rawMetrics   `yaml:"metrics"`
	Language        string       `yaml:"language"`
	IconStyle       string       `yaml:"icon_style"`
	Icons           rawIcons     `yaml:"icons"`
	Discovery       rawDiscovery `yaml:"discovery"`
}

type rawSources struct {
	Sources map[string]struct {
		Type        string            `yaml:"type"`
		URL         string            `yaml:"url"`
		Headers     map[string]string `yaml:"headers"`
		Timeout     string            `yaml:"timeout"`
		Token       string            `yaml:"token"`
		BasicAuth   *BasicAuth        `yaml:"basic_auth"`
		Login       *rawLogin         `yaml:"login"`
		OAuth2      *rawOAuth2        `yaml:"oauth2"`
		Database    string            `yaml:"database"`
		rawSourceM2 `yaml:",inline"`
	} `yaml:"sources"`
}

type rawBinding struct {
	Label    string   `yaml:"label"`
	Source   string   `yaml:"source"`
	Query    string   `yaml:"query"`
	Unit     string   `yaml:"unit"`
	Decimals *int     `yaml:"decimals"`
	Warn     *float64 `yaml:"warn"`
	Crit     *float64 `yaml:"crit"`
	Max      *float64 `yaml:"max"`
	Below    bool     `yaml:"below"`
}

type rawTile struct {
	ID        string       `yaml:"id"`
	Title     string       `yaml:"title"`
	Icon      string       `yaml:"icon"`
	Href      string       `yaml:"href"`
	Widget    string       `yaml:"widget"`
	Size      string       `yaml:"size"`
	Check     *Check       `yaml:"check"`
	Values    []rawBinding `yaml:"values"`
	Sparkline bool         `yaml:"sparkline"`
	Series    []rawBinding `yaml:"series"`
	Range     string       `yaml:"range"`
	Interval  string       `yaml:"interval"`
	Mobile    *rawMobile   `yaml:"mobile"`
	Keywords  []string     `yaml:"keywords"`
	IconColor string       `yaml:"icon_color"`

	// Widget template (see templates.go); expanded before buildTile.
	Template string            `yaml:"template"`
	Params   map[string]string `yaml:"params"`

	// Set by expandTemplate from the template's meta.hints; not a
	// dashboard.yaml field.
	Hints map[string]string `yaml:"-"`
}

type rawDashboard struct {
	Kiosks map[string]rawKiosk `yaml:"kiosks"`
	Pages  []struct {
		Name   string `yaml:"name"`
		Groups []struct {
			Name      string    `yaml:"name"`
			ShowTitle bool      `yaml:"show_title"`
			Tiles     []rawTile `yaml:"tiles"`
		} `yaml:"groups"`
	} `yaml:"pages"`
}

// Load reads ezdash.yaml (optional), sources.yaml and dashboard.yaml from dir,
// resolving secret references against the process environment.
func Load(dir string) (*Config, error) { return LoadWith(dir, secrets.FromEnv()) }

// LoadWith is Load with an explicit secrets Resolver. Secret references in
// source URLs and headers are only checked (syntax and allowed namespace, not
// existence), never expanded: Config keeps the unexpanded ${...} strings.
func LoadWith(dir string, r secrets.Resolver) (*Config, error) {
	return loadWith(dir, r, false)
}

// LoadStrictWith is LoadWith for configs about to be written by the editor:
// dashboard.yaml tile checks must set exactly one kind, as for discovered
// tiles. LoadWith accepts (with a warning) the older forms: http and tcp
// both set (http wins) and an empty check (no check).
func LoadStrictWith(dir string, r secrets.Resolver) (*Config, error) {
	return loadWith(dir, r, true)
}

func loadWith(dir string, r secrets.Resolver, strict bool) (*Config, error) {
	c := &Config{}
	if err := loadSettings(dir, c, r); err != nil {
		return nil, err
	}
	if err := loadSources(dir, c, r); err != nil {
		return nil, err
	}
	if err := loadDashboard(dir, c, r, strict); err != nil {
		return nil, err
	}
	for _, w := range c.Warnings {
		log.Printf("config: warning: %s", w)
	}
	return c, nil
}

func decode(dir, name string, optional bool, out any) (bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		if optional && errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("%s: %w", name, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("%s: %w", name, err)
	}
	return true, nil
}

func parseDur(s string, def time.Duration) (time.Duration, error) {
	if s == "" {
		return def, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, err
	}
	if d <= 0 {
		return 0, fmt.Errorf("duration must be positive: %q", s)
	}
	return d, nil
}

// LoadSources loads and validates only sources.yaml (template sources are
// not included; templates cannot define script sources).
func LoadSources(dir string, r secrets.Resolver) (map[string]SourceConfig, error) {
	c := &Config{}
	if err := loadSources(dir, c, r); err != nil {
		return nil, err
	}
	return c.Sources, nil
}

// LoadSettings loads and validates only ezdash.yaml.
func LoadSettings(dir string, r secrets.Resolver) (Settings, error) {
	c := &Config{}
	if err := loadSettings(dir, c, r); err != nil {
		return Settings{}, err
	}
	return c.Settings, nil
}

func loadSettings(dir string, c *Config, sr secrets.Resolver) error {
	var r rawSettings
	if _, err := decode(dir, "ezdash.yaml", true, &r); err != nil {
		return err
	}
	c.Settings = Settings{Title: r.Title}
	if err := checkSettingsM5(&r, &c.Settings); err != nil {
		return err
	}
	if c.Settings.Title == "" {
		c.Settings.Title = "Home"
	}
	if c.Settings.Theme == "" {
		c.Settings.Theme = "graphite"
	}
	d, err := parseDur(r.DefaultInterval, 30*time.Second)
	if err != nil {
		return fmt.Errorf("ezdash.yaml: default_interval: %w", err)
	}
	c.Settings.DefaultInterval = d
	if c.Settings.Auth, err = buildAuth(r.Auth, sr); err != nil {
		return err
	}
	loadMetrics(r.Metrics, &c.Settings)
	if c.Settings.Language, err = buildLanguage(r.Language); err != nil {
		return err
	}
	if err := buildIcons(r.IconStyle, r.Icons, &c.Settings); err != nil {
		return err
	}
	if c.Settings.Discovery, err = buildDiscovery(r.Discovery); err != nil {
		return err
	}
	return loadHistory(r.History, &c.Settings)
}

func loadSources(dir string, c *Config, r secrets.Resolver) error {
	var raw rawSources
	if _, err := decode(dir, "sources.yaml", false, &raw); err != nil {
		return err
	}
	c.Sources = map[string]SourceConfig{}
	for name, s := range raw.Sources {
		if !sourceTypes[s.Type] {
			return fmt.Errorf("sources.yaml: sources.%s: unknown type %q", name, s.Type)
		}
		if s.URL == "" && s.Type != "script" {
			return fmt.Errorf("sources.yaml: sources.%s: url is required", name)
		}
		if err := r.Check(s.URL); err != nil {
			return fmt.Errorf("sources.yaml: sources.%s: url: %w", name, err)
		}
		for h, v := range s.Headers {
			if err := r.Check(v); err != nil {
				return fmt.Errorf("sources.yaml: sources.%s: headers.%s: %w", name, h, err)
			}
		}
		if err := checkToken(s.Token, r); err != nil {
			return fmt.Errorf("sources.yaml: sources.%s: token: %w", name, err)
		}
		if err := checkBasicAuth(s.Type, s.BasicAuth, s.Headers, r); err != nil {
			return fmt.Errorf("sources.yaml: sources.%s: %w", name, err)
		}
		login, err := buildLogin(s.Type, s.Login, r)
		if err != nil {
			return fmt.Errorf("sources.yaml: sources.%s: %w", name, err)
		}
		oauth, err := buildOAuth2(s.Type, s.OAuth2, s.Headers, s.Token, s.BasicAuth, s.Login, r)
		if err != nil {
			return fmt.Errorf("sources.yaml: sources.%s: %w", name, err)
		}
		if err := checkDatabase(s.Type, s.Database); err != nil {
			return fmt.Errorf("sources.yaml: sources.%s: %w", name, err)
		}
		to, err := parseDur(s.Timeout, 10*time.Second)
		if err != nil {
			return fmt.Errorf("sources.yaml: sources.%s: timeout: %w", name, err)
		}
		sc := SourceConfig{Name: name, Type: s.Type, URL: s.URL, Headers: s.Headers, Timeout: to, Token: s.Token,
			BasicAuth: s.BasicAuth, Login: login, OAuth2: oauth, Database: s.Database}
		if err := checkSourceM2(dir, name, &sc, s.rawSourceM2, r); err != nil {
			return err
		}
		c.Sources[name] = sc
	}
	return nil
}

func loadDashboard(dir string, c *Config, res secrets.Resolver, strict bool) error {
	var r rawDashboard
	if _, err := decode(dir, "dashboard.yaml", false, &r); err != nil {
		return err
	}
	ids := map[string]bool{}
	tpls := map[string]*template{}
	for pi, rp := range r.Pages {
		p := Page{Name: rp.Name}
		for gi, rg := range rp.Groups {
			g := Group{Name: rg.Name, ShowTitle: rg.ShowTitle}
			for ti, rt := range rg.Tiles {
				path := fmt.Sprintf("dashboard.yaml: pages[%d].groups[%d].tiles[%d]", pi, gi, ti)
				tplName := rt.Template
				rt, err := expandTemplate(dir, c, res, rt, tpls)
				if err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
				if !strict {
					var w string
					if rt.Check, w = legacyCheck(rt.Check); w != "" {
						c.Warnings = append(c.Warnings, fmt.Sprintf("%s (%s): %s", path, tileName(rt), w))
					}
				}
				t, err := buildTile(c, rt, fmt.Sprintf("p%d-g%d-t%d", pi, gi, ti))
				if err != nil && tplName != "" {
					err = fmt.Errorf("template %q: %w", tplName, err)
				}
				if err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
				if ids[t.ID] {
					return fmt.Errorf("%s: duplicate id %q", path, t.ID)
				}
				ids[t.ID] = true
				g.Tiles = append(g.Tiles, t)
			}
			p.Groups = append(p.Groups, g)
		}
		c.Pages = append(c.Pages, p)
	}
	return buildKiosks(r.Kiosks, c)
}

// legacyCheck maps the dashboard.yaml check forms older releases accepted
// onto the strict one-kind form: http and tcp both set run only http, and an
// empty check is no check. The returned warning is empty if c needed no
// change. Docker and kubernetes checks are new, so they get no leniency.
func legacyCheck(c *Check) (*Check, string) {
	switch {
	case c == nil || c.Docker != "" || c.Kubernetes != "":
		return c, ""
	case c.HTTP != "" && c.TCP != "":
		return &Check{HTTP: c.HTTP}, "check sets both http and tcp; only http is used, remove tcp"
	case c.HTTP == "" && c.TCP == "":
		return nil, "check sets no kind and is ignored; set one of http, tcp, docker or kubernetes or remove it"
	}
	return c, ""
}

// tileName names a tile in a warning: its id, else its title.
func tileName(r rawTile) string {
	if r.ID != "" {
		return "id " + strconv.Quote(r.ID)
	}
	return "title " + strconv.Quote(r.Title)
}

func buildTile(c *Config, r rawTile, autoID string) (Tile, error) {
	t := Tile{ID: r.ID, Title: r.Title, Icon: r.Icon, Href: r.Href, Widget: r.Widget,
		Check: r.Check, Sparkline: r.Sparkline, Hints: r.Hints, Template: r.Template, IconColor: r.IconColor}
	if t.ID == "" {
		t.ID = autoID
	}
	if !widgets[t.Widget] {
		return t, fmt.Errorf("unknown widget %q", t.Widget)
	}
	if err := checkHref(t.Href); err != nil {
		return t, err
	}
	if t.Check != nil {
		if err := checkCheck(*t.Check); err != nil {
			return t, err
		}
	}
	if r.IconColor != "" && r.IconColor != "mono" && r.IconColor != "brand" {
		return t, errors.New("icon_color: must be mono or brand")
	}
	var err error
	if t.Size, err = ParseSize(r.Size); err != nil {
		return t, fmt.Errorf("size: %w", err)
	}
	if t.Interval, err = parseDur(r.Interval, c.Settings.DefaultInterval); err != nil {
		return t, fmt.Errorf("interval: %w", err)
	}
	defRange := time.Duration(0)
	switch {
	case t.Widget == "timeseries":
		defRange = 6 * time.Hour
	case t.Sparkline:
		defRange = time.Hour
	}
	if t.Range, err = parseDur(r.Range, defRange); err != nil {
		return t, fmt.Errorf("range: %w", err)
	}
	if t.Widget == "stat" && len(r.Values) == 0 {
		return t, errors.New("stat widget requires values")
	}
	if t.Widget == "stat" && len(r.Values) > maxStatValues {
		return t, fmt.Errorf("stat widget allows at most %d values, got %d", maxStatValues, len(r.Values))
	}
	if err := checkTileM2(t, r); err != nil {
		return t, err
	}
	if err := checkTileM5(&t, r); err != nil {
		return t, err
	}
	if t.Widget == "timeseries" && len(r.Series) == 0 {
		return t, errors.New("timeseries widget requires series")
	}
	if t.Values, err = buildBindings(c, r.Values); err != nil {
		return t, err
	}
	if t.Series, err = buildBindings(c, r.Series); err != nil {
		return t, err
	}
	return t, nil
}

// checkHref allows only absolute http(s) links, so a tile link can never run
// script (javascript:, data:, ...) in the dashboard's origin.
func checkHref(h string) error {
	if h == "" {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(h))
	if err != nil {
		return errors.New("href: invalid URL")
	}
	if s := strings.ToLower(u.Scheme); (s != "http" && s != "https") || u.Host == "" {
		return errors.New("href: only absolute http:// or https:// URLs are allowed")
	}
	return nil
}

func buildBindings(c *Config, in []rawBinding) ([]Binding, error) {
	var out []Binding
	for _, b := range in {
		src, ok := c.Sources[b.Source]
		if !ok {
			return nil, fmt.Errorf("unknown source %q", b.Source)
		}
		if b.Query == "" {
			return nil, errors.New("binding requires query")
		}
		if src.Type == "influxdb" {
			if err := checkInfluxQuery(b.Query); err != nil {
				return nil, err
			}
		}
		out = append(out, Binding(b))
	}
	return out, nil
}

// ParseSize parses "s", "m", "l", "xl", "WxH" or "" (default m).
func ParseSize(s string) (Size, error) {
	switch s {
	case "", "m":
		return Size{2, 2}, nil
	case "s":
		return Size{2, 1}, nil
	case "l":
		return Size{4, 2}, nil
	case "xl":
		return Size{8, 2}, nil
	}
	ws, hs, ok := strings.Cut(s, "x")
	w, err1 := strconv.Atoi(ws)
	h, err2 := strconv.Atoi(hs)
	if !ok || err1 != nil || err2 != nil {
		return Size{}, fmt.Errorf("invalid size %q", s)
	}
	if w < 1 || w > maxW || h < 1 || h > maxH {
		return Size{}, fmt.Errorf("size %q out of range (1..%d x 1..%d)", s, maxW, maxH)
	}
	return Size{w, h}, nil
}
