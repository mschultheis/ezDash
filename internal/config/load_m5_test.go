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
