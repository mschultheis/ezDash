package config

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	testutil.Require(t, os.WriteFile(path, []byte(content), 0o644) == nil)
}

func pageYAML(name string) string {
	return "pages:\n  - name: " + name + "\n    groups: []\n"
}

func newDir(t *testing.T) string {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "sources.yaml"), "sources: {}\n")
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), pageYAML("Home"))
	return dir
}

func TestNewStoreFailsOnInvalid(t *testing.T) {
	_, err := NewStore(t.TempDir())
	testutil.Require(t, err != nil, "expected error")
}

func TestReloadKeepsLastGood(t *testing.T) {
	dir := newDir(t)
	s, err := NewStore(dir)
	testutil.Require(t, err == nil, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan *Config, 4)
	go s.Watch(ctx, 20*time.Millisecond, func(c *Config) { changed <- c })

	dash := filepath.Join(dir, "dashboard.yaml")
	writeFile(t, dash, "pages: [ {name: X") // broken
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := s.Current(); err != nil {
			break
		}
		testutil.Require(t, time.Now().Before(deadline), "error never surfaced")
		time.Sleep(10 * time.Millisecond)
	}
	c, err := s.Current()
	testutil.Require(t, err != nil)
	testutil.Eq(t, c.Pages[0].Name, "Home")
	select {
	case <-changed:
		t.Fatal("onChange called for failed reload")
	default:
	}

	writeFile(t, dash, pageYAML("Neu"))
	select {
	case got := <-changed:
		testutil.Eq(t, got.Pages[0].Name, "Neu")
	case <-time.After(2 * time.Second):
		t.Fatal("no change notification")
	}
	c, err = s.Current()
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Pages[0].Name, "Neu")
}

func TestWatchDetectsAddedFile(t *testing.T) {
	dir := newDir(t)
	s, err := NewStore(dir)
	testutil.Require(t, err == nil, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan *Config, 4)
	go s.Watch(ctx, 20*time.Millisecond, func(c *Config) { changed <- c })
	writeFile(t, filepath.Join(dir, "ezdash.yaml"), "title: Added\n")
	select {
	case got := <-changed:
		testutil.Eq(t, got.Settings.Title, "Added")
	case <-time.After(2 * time.Second):
		t.Fatal("added file not detected")
	}
}

func TestWatchStopsOnCancel(t *testing.T) {
	s, err := NewStore(newDir(t))
	testutil.Require(t, err == nil, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Watch(ctx, 10*time.Millisecond, nil); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Watch did not return")
	}
}
