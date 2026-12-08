package config

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mschultheis/ezdash/internal/theme"
)

// checkSettingsM5 validates the theme setting and fills Settings.Theme and
// Settings.ThemeLight.
func checkSettingsM5(r *rawSettings, s *Settings) error {
	t := r.Theme
	if t.Pair {
		if t.Dark == "" {
			return fmt.Errorf("ezdash.yaml: theme.dark is required")
		}
		if t.Light == "" {
			return fmt.Errorf("ezdash.yaml: theme.light is required")
		}
	}
	for _, n := range []struct{ key, name string }{{"theme.dark", t.Dark}, {"theme.light", t.Light}} {
		if n.name != "" && !theme.ValidName(n.name) {
			return fmt.Errorf("ezdash.yaml: %s: invalid theme name %q", n.key, n.name)
		}
	}
	s.Theme, s.ThemeLight = t.Dark, t.Light
	var err error
	s.Search, err = buildSearch(r.Search)
	return err
}

// snapshotM5 lists the extra files that trigger a reload when they change:
// user themes and custom.css.
func snapshotM5(dir string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, "themes", "*.yaml"))
	return append(files, filepath.Join(dir, "custom.css"))
}

const (
	maxKeywords   = 10
	maxKeywordLen = 40
	defaultSearch = "https://duckduckgo.com/?q={q}"
)

var kioskName = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// checkTileM5 validates and fills the M5 tile fields: mobile and keywords.
func checkTileM5(t *Tile, r rawTile) error {
	if r.Mobile != nil {
		m, err := buildMobile(*r.Mobile)
		if err != nil {
			return err
		}
		t.Mobile = &m
	}
	if len(r.Keywords) > maxKeywords {
		return fmt.Errorf("keywords: at most %d allowed, got %d", maxKeywords, len(r.Keywords))
	}
	for i, k := range r.Keywords {
		k = strings.TrimSpace(k)
		if n := utf8.RuneCountInString(k); n < 1 || n > maxKeywordLen {
			return fmt.Errorf("keywords[%d]: must be 1-%d characters", i, maxKeywordLen)
		}
		t.Keywords = append(t.Keywords, k)
	}
	return nil
}

func buildMobile(r rawMobile) (MobileOpts, error) {
	for k := range r.Extra {
		return MobileOpts{}, fmt.Errorf("mobile: unknown field %s", k)
	}
	m := MobileOpts{Hide: r.Hide}
	switch r.Size {
	case "":
	case "s":
		m.W, m.H = 2, 1
	case "m":
		m.W, m.H = 3, 1
	case "l":
		m.W, m.H = 6, 2
	default:
		w, h, ok := strings.Cut(r.Size, "x")
		var wi, hi int
		_, e1 := fmt.Sscanf(w, "%d", &wi)
		_, e2 := fmt.Sscanf(h, "%d", &hi)
		if !ok || e1 != nil || e2 != nil || fmt.Sprint(wi) != w || fmt.Sprint(hi) != h || wi < 1 || wi > 6 || hi < 1 || hi > 4 {
			return MobileOpts{}, fmt.Errorf("mobile.size: %q is not s, m, l or WxH (W 1-6, H 1-4)", r.Size)
		}
		m.W, m.H = wi, hi
	}
	return m, nil
}

// buildKiosks validates the kiosk profiles against the loaded pages.
func buildKiosks(in map[string]rawKiosk, c *Config) error {
	if len(in) == 0 {
		return nil
	}
	known := map[string]bool{}
	var all []string
	for _, p := range c.Pages {
		known[p.Name] = true
		all = append(all, p.Name)
	}
	names := make([]string, 0, len(in))
	for n := range in {
		names = append(names, n)
	}
	sort.Strings(names)
	c.Kiosks = map[string]Kiosk{}
	for _, name := range names {
		r := in[name]
		if !kioskName.MatchString(name) {
			return fmt.Errorf("dashboard.yaml: kiosks.%q: invalid kiosk name (use a-z, 0-9 and -, 1-32 characters)", name)
		}
		k := Kiosk{Name: name, Pages: r.Pages, Rows: r.Rows}
		if len(k.Pages) == 0 {
			k.Pages = all
		}
		for i, p := range k.Pages {
			if !known[p] {
				return fmt.Errorf("dashboard.yaml: kiosks.%s.pages[%d]: unknown page %q", name, i, p)
			}
		}
		for _, d := range []struct {
			key      string
			raw      string
			def      time.Duration
			min, max time.Duration
			dst      *time.Duration
		}{
			{"interval", r.Interval, 20 * time.Second, 5 * time.Second, time.Hour, &k.Interval},
			{"pause", r.Pause, time.Minute, 5 * time.Second, time.Hour, &k.Pause},
			{"detail_timeout", r.DetailTimeout, 30 * time.Second, 5 * time.Second, 10 * time.Minute, &k.DetailTimeout},
		} {
			v, err := parseDur(d.raw, d.def)
			if err != nil {
				return fmt.Errorf("dashboard.yaml: kiosks.%s.%s: %w", name, d.key, err)
			}
			if v < d.min || v > d.max {
				return fmt.Errorf("dashboard.yaml: kiosks.%s.%s: must be between %s and %s", name, d.key, d.min, d.max)
			}
			*d.dst = v
		}
		if k.Rows != 0 && (k.Rows < 2 || k.Rows > 12) {
			return fmt.Errorf("dashboard.yaml: kiosks.%s.rows: must be 0 (automatic) or 2-12", name)
		}
		c.Kiosks[name] = k
	}
	return nil
}

// buildSearch validates the web-search URL template (default DuckDuckGo).
func buildSearch(r rawSearch) (Search, error) {
	if r.URL == "" {
		return Search{URL: defaultSearch}, nil
	}
	u, err := url.Parse(r.URL)
	switch {
	case err != nil, u.Host == "", u.Scheme != "http" && u.Scheme != "https":
		return Search{}, fmt.Errorf("ezdash.yaml: search.url: must be an absolute http:// or https:// URL")
	case strings.Count(r.URL, "{q}") != 1:
		return Search{}, fmt.Errorf("ezdash.yaml: search.url: must contain {q} exactly once")
	}
	return Search{URL: r.URL}, nil
}
