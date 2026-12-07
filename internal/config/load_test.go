package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestLoadValid(t *testing.T) {
	c, err := Load("testdata/valid")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Settings.Title, "Home")
	testutil.Eq(t, c.Settings.Theme, "graphite")
	testutil.Eq(t, c.Settings.DefaultInterval, 30*time.Second)
	tile := c.Pages[0].Groups[0].Tiles[0]
	testutil.Eq(t, tile.ID, "p0-g0-t0")
	testutil.Eq(t, tile.Size, Size{W: 4, H: 2})
	testutil.Eq(t, tile.Interval, 30*time.Second)
	ts := c.Pages[0].Groups[0].Tiles[1]
	testutil.Eq(t, ts.Range, 6*time.Hour)
	testutil.Eq(t, ts.Size, Size{W: 4, H: 2})
	testutil.Eq(t, c.Pages[0].Groups[0].Tiles[2].ID, "svc")
	testutil.Eq(t, c.Pages[0].Groups[0].Tiles[2].Size, Size{W: 2, H: 2})
	testutil.Eq(t, c.Sources["vm"].Timeout, 10*time.Second)
	testutil.Eq(t, c.Sources["vm"].Name, "vm")
	testutil.Eq(t, *tile.Values[0].Warn, 80.0)
}

func TestLoadMissingFiles(t *testing.T) {
	_, err := Load("testdata/does-not-exist")
	testutil.Require(t, err != nil, "expected error for missing sources.yaml")
}

func TestParseSize(t *testing.T) {
	good := map[string]Size{"s": {2, 1}, "m": {2, 2}, "l": {4, 2}, "xl": {8, 2}, "3x1": {3, 1}, "": {2, 2}, "8x6": {8, 6}}
	for in, want := range good {
		got, err := ParseSize(in)
		testutil.Require(t, err == nil, in, ": ", err)
		testutil.Eq(t, got, want)
	}
	for _, bad := range []string{"9x1", "0x2", "4x0", "4x7", "big", "4x", "x2", "4x2x1"} {
		_, err := ParseSize(bad)
		testutil.Require(t, err != nil, "expected error for ", bad)
	}
}

func TestLoadRejects(t *testing.T) {
	cases := map[string]string{
		"unknown-source":       `dashboard.yaml: pages[0].groups[0].tiles[1]: unknown source "vmx"`,
		"unknown-widget":       `dashboard.yaml: pages[0].groups[0].tiles[1]: unknown widget "gauge"`,
		"timeseries-no-series": `dashboard.yaml: pages[0].groups[0].tiles[1]: timeseries widget requires series`,
		"stat-no-values":       `dashboard.yaml: pages[0].groups[0].tiles[1]: stat widget requires values`,
		"stat-too-many-values": `dashboard.yaml: pages[0].groups[0].tiles[1]: stat widget allows at most 3 values, got 4`,
		"duplicate-id":         `dashboard.yaml: pages[0].groups[0].tiles[2]: duplicate id "a"`,
		"invalid-size":         `dashboard.yaml: pages[0].groups[0].tiles[1]: size:`,
		"unknown-source-type":  `sources.yaml: sources.vm: unknown type "influx"`,
		"bad-href":             `dashboard.yaml: pages[0].groups[0].tiles[1]: href: only absolute http:// or https:// URLs are allowed`,
		"relative-href":        `dashboard.yaml: pages[0].groups[0].tiles[0]: href: only absolute http:// or https:// URLs are allowed`,
	}
	for dir, want := range cases {
		_, err := Load("testdata/" + dir)
		testutil.Require(t, err != nil, dir, ": expected error")
		testutil.Require(t, strings.Contains(err.Error(), want), dir, ": got ", err.Error(), " want ", want)
	}
}

func TestLoadSecretRefs(t *testing.T) {
	write := func(headers string) string {
		d := t.TempDir()
		testutil.Require(t, os.WriteFile(filepath.Join(d, "dashboard.yaml"), []byte("pages: []\n"), 0o600) == nil, "write")
		src := "sources:\n  vm:\n    type: prometheus\n    url: http://vm\n    headers:\n      X-Key: \"" + headers + "\"\n"
		testutil.Require(t, os.WriteFile(filepath.Join(d, "sources.yaml"), []byte(src), 0o600) == nil, "write")
		return d
	}
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: t.TempDir()}
	_, err := LoadWith(write("${HOME}"), r)
	testutil.Require(t, err != nil, "expected error for ${HOME}")
	testutil.Require(t, strings.Contains(err.Error(), "headers.X-Key"), err)
	c, err := LoadWith(write("${EZDASH_SECRET_X}"), r)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Sources["vm"].Headers["X-Key"], "${EZDASH_SECRET_X}")
}
