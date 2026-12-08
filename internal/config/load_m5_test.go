package config

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestThemeSetting(t *testing.T) {
	ok := map[string]struct{ yaml, dark, light string }{
		"scalar": {"theme: daylight\n", "daylight", ""},
		"pair":   {"theme: {dark: graphite, light: daylight}\n", "graphite", "daylight"},
		"none":   {"title: x\n", "graphite", ""},
	}
	for n, c := range ok {
		dir := newDir(t)
		writeFile(t, filepath.Join(dir, "ezdash.yaml"), c.yaml)
		cfg, err := Load(dir)
		testutil.Require(t, err == nil, n, err)
		testutil.Eq(t, cfg.Settings.Theme, c.dark)
		testutil.Eq(t, cfg.Settings.ThemeLight, c.light)
	}
	bad := map[string]struct{ yaml, want string }{
		"no light": {"theme: {dark: graphite}\n", "ezdash.yaml: theme.light is required"},
		"no dark":  {"theme: {light: daylight}\n", "ezdash.yaml: theme.dark is required"},
		"bad name": {"theme: {dark: \"../x\", light: daylight}\n", "invalid theme name"},
		"bad one":  {"theme: ../x\n", "invalid theme name"},
		"number":   {"theme: 5\n", "theme must be a string or {dark, light}"},
		"unknown":  {"theme: {dark: a, light: b, mid: c}\n", "mid"},
	}
	for n, c := range bad {
		dir := newDir(t)
		writeFile(t, filepath.Join(dir, "ezdash.yaml"), c.yaml)
		_, err := Load(dir)
		testutil.Require(t, err != nil && strings.Contains(err.Error(), c.want), n, ": ", err)
	}
}

func TestWatchThemes(t *testing.T) {
	dir := newDir(t)
	s, err := NewStore(dir)
	testutil.Require(t, err == nil, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan *Config, 8)
	go s.Watch(ctx, 20*time.Millisecond, func(c *Config) { changed <- c }, nil)
	testutil.Require(t, os.MkdirAll(filepath.Join(dir, "themes"), 0o755) == nil)
	for _, f := range []string{"themes/x.yaml", "custom.css"} {
		writeFile(t, filepath.Join(dir, f), "a")
		select {
		case <-changed:
		case <-time.After(2 * time.Second):
			t.Fatalf("%s change not detected", f)
		}
	}
}

// loadDash loads a config whose dashboard.yaml is the given text.
func loadDash(t *testing.T, dash string) (*Config, error) {
	t.Helper()
	dir := newDir(t)
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), dash)
	return Load(dir)
}

func tileDash(tileExtra string) string {
	return "pages:\n- name: Home\n  groups:\n  - tiles:\n    - {widget: link, title: x, href: \"https://x.test\"" + tileExtra + "}\n"
}

func TestMobileOpts(t *testing.T) {
	ok := map[string]*MobileOpts{
		", mobile: {size: 3x1}":            {W: 3, H: 1},
		", mobile: {hide: true}":           {Hide: true},
		", mobile: {size: l}":              {W: 6, H: 2},
		", mobile: {size: s}":              {W: 2, H: 1},
		", mobile: {size: m, hide: false}": {W: 3, H: 1},
		", mobile: {size: 6x4}":            {W: 6, H: 4},
		"":                                 nil,
	}
	for extra, want := range ok {
		c, err := loadDash(t, tileDash(extra))
		testutil.Require(t, err == nil, extra, err)
		testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].Mobile, want)
	}
	for _, extra := range []string{", mobile: {size: 7x1}", ", mobile: {size: 2x5}", ", mobile: {size: 0x1}", ", mobile: {size: big}"} {
		_, err := loadDash(t, tileDash(extra))
		testutil.Require(t, err != nil && strings.Contains(err.Error(), "tiles[0]: mobile.size"), extra, ": ", err)
	}
	_, err := loadDash(t, tileDash(", mobile: {foo: 1}"))
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "tiles[0]: mobile: unknown field foo"), err)
}

func TestKeywords(t *testing.T) {
	c, err := loadDash(t, tileDash(`, keywords: ["  nas ", "backup"]`))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].Keywords, []string{"nas", "backup"})

	many := strings.Repeat(`"k", `, 11)
	for n, extra := range map[string]string{
		"eleven": ", keywords: [" + many + "]",
		"empty":  `, keywords: ["a", "  "]`,
		"long":   `, keywords: ["` + strings.Repeat("x", 41) + `"]`,
	} {
		_, err := loadDash(t, tileDash(extra))
		testutil.Require(t, err != nil && strings.Contains(err.Error(), "tiles[0]: keywords"), n, ": ", err)
	}
	c, err = loadDash(t, tileDash(`, keywords: ["`+strings.Repeat("ä", 40)+`"]`))
	testutil.Require(t, err == nil, "40 runes must pass: ", err)
	_ = c
}

const kioskPages = "pages:\n- {name: Home, groups: []}\n- {name: Netz, groups: []}\n- {name: Lab, groups: []}\n"

func TestKiosks(t *testing.T) {
	c, err := loadDash(t, kioskPages+`kiosks:
  rack:
    pages: [Home, Netz]
    interval: 20s
    pause: 60s
    detail_timeout: 30s
    rows: 4
`)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Kiosks["rack"], Kiosk{Name: "rack", Pages: []string{"Home", "Netz"},
		Interval: 20 * time.Second, Pause: time.Minute, DetailTimeout: 30 * time.Second, Rows: 4})

	c, err = loadDash(t, kioskPages+"kiosks:\n  wall: {}\n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Kiosks["wall"], Kiosk{Name: "wall", Pages: []string{"Home", "Netz", "Lab"},
		Interval: 20 * time.Second, Pause: time.Minute, DetailTimeout: 30 * time.Second})

	c, err = loadDash(t, kioskPages)
	testutil.Require(t, err == nil && len(c.Kiosks) == 0, err)

	bad := map[string]string{
		"interval: 2s":       "dashboard.yaml: kiosks.k.interval",
		"interval: 2h":       "dashboard.yaml: kiosks.k.interval",
		"pause: 1s":          "dashboard.yaml: kiosks.k.pause",
		"detail_timeout: 1h": "dashboard.yaml: kiosks.k.detail_timeout",
		"rows: 13":           "dashboard.yaml: kiosks.k.rows",
		"rows: 1":            "dashboard.yaml: kiosks.k.rows",
		"pages: [Nope]":      `dashboard.yaml: kiosks.k.pages[0]: unknown page "Nope"`,
		"interval: soon":     "dashboard.yaml: kiosks.k.interval",
	}
	for body, want := range bad {
		_, err := loadDash(t, kioskPages+"kiosks:\n  k: {"+body+"}\n")
		testutil.Require(t, err != nil && strings.Contains(err.Error(), want), body, ": ", err)
	}
	for _, name := range []string{"Rack", "a_b", strings.Repeat("a", 33), `"a b"`} {
		_, err := loadDash(t, kioskPages+"kiosks:\n  "+name+": {}\n")
		testutil.Require(t, err != nil && strings.Contains(err.Error(), "invalid kiosk name"), name, ": ", err)
	}
}

func TestSearch(t *testing.T) {
	load := func(y string) (*Config, error) {
		dir := newDir(t)
		if y != "" {
			writeFile(t, filepath.Join(dir, "ezdash.yaml"), y)
		}
		return Load(dir)
	}
	c, err := load("")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Settings.Search, Search{URL: "https://duckduckgo.com/?q={q}"})
	c, err = load("search: {url: \"http://wiki.lan/s?q={q}\"}\n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Settings.Search.URL, "http://wiki.lan/s?q={q}")
	for _, u := range []string{"ftp://x/{q}", "https://x/", "https://x/{q}/{q}", "javascript:{q}", "https:///{q}", "//x/{q}"} {
		_, err := load("search: {url: \"" + u + "\"}\n")
		testutil.Require(t, err != nil && strings.Contains(err.Error(), "ezdash.yaml: search.url"), u, ": ", err)
	}
}
