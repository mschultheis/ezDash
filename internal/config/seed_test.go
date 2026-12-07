package config

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/mschultheis/ezdash/examples"
	"github.com/mschultheis/ezdash/internal/testutil"
	"io/fs"
)

func fallbackFS() fs.FS {
	return fstest.MapFS{
		"ezdash.yaml":    {Data: []byte("title: FB\n")},
		"sources.yaml":   {Data: []byte("sources: {}\n")},
		"dashboard.yaml": {Data: []byte("pages: []\n")},
	}
}

func TestSeedOnlyWhenEmpty(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg") // does not exist yet
	seeded, err := SeedIfEmpty(dir, filepath.Join(t.TempDir(), "none"), fallbackFS())
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, seeded, true)
	b, err := os.ReadFile(filepath.Join(dir, "dashboard.yaml"))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, string(b), "pages: []\n")

	custom := []byte("pages: [] # mine\n")
	testutil.Require(t, os.WriteFile(filepath.Join(dir, "dashboard.yaml"), custom, 0o644) == nil)
	seeded, err = SeedIfEmpty(dir, "", fallbackFS())
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, seeded, false)
	b, _ = os.ReadFile(filepath.Join(dir, "dashboard.yaml"))
	testutil.Eq(t, string(b), string(custom))
}

func TestSeedPrefersSeedDir(t *testing.T) {
	seed := t.TempDir()
	testutil.Require(t, os.WriteFile(filepath.Join(seed, "dashboard.yaml"), []byte("pages: [] # seed\n"), 0o644) == nil)
	dir := t.TempDir()
	seeded, err := SeedIfEmpty(dir, seed, fallbackFS())
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, seeded, true)
	b, _ := os.ReadFile(filepath.Join(dir, "dashboard.yaml"))
	testutil.Eq(t, string(b), "pages: [] # seed\n")
	_, err = os.Stat(filepath.Join(dir, "ezdash.yaml"))
	testutil.Require(t, err != nil, "fallback must not be mixed in")
}

func TestSeedEmptySeedDirFallsBack(t *testing.T) {
	dir := t.TempDir()
	seeded, err := SeedIfEmpty(dir, t.TempDir(), fallbackFS())
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, seeded, true)
	_, err = os.Stat(filepath.Join(dir, "ezdash.yaml"))
	testutil.Require(t, err == nil, err)
}

func TestExampleConfigLoads(t *testing.T) {
	sub, err := fs.Sub(examples.Config, "config")
	testutil.Require(t, err == nil, err)
	dir := t.TempDir()
	seeded, err := SeedIfEmpty(dir, "", sub)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, seeded, true)
	c, err := Load(dir)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Pages[0].Name, "Home")
	testutil.Eq(t, c.Pages[0].Groups[0].Name, "Demo")
	tiles := c.Pages[0].Groups[0].Tiles
	testutil.Eq(t, tiles[0].Widget, "link")
	testutil.Eq(t, tiles[1].Check.HTTP, "http://localhost:8080/healthz")
}
