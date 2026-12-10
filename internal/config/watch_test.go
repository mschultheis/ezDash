package config

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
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
	go s.Watch(ctx, 20*time.Millisecond, func(c *Config) { changed <- c }, nil)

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
	go s.Watch(ctx, 20*time.Millisecond, func(c *Config) { changed <- c }, nil)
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
	go func() { s.Watch(ctx, 10*time.Millisecond, nil, nil); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Watch did not return")
	}
}

func TestWatchErrorNotifiedOnEveryFailedReload(t *testing.T) {
	dir := newDir(t)
	s, err := NewStore(dir)
	testutil.Require(t, err == nil, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errs := make(chan error, 8)
	go s.Watch(ctx, 10*time.Millisecond, nil, func(err error) { errs <- err })

	dash := filepath.Join(dir, "dashboard.yaml")
	writeFile(t, dash, "pages: [ {name: X") // broken
	select {
	case err := <-errs:
		testutil.Require(t, err != nil && strings.Contains(err.Error(), "dashboard.yaml"), err)
	case <-time.After(2 * time.Second):
		t.Fatal("no error notification")
	}

	// Unchanged files do not trigger a reload.
	time.Sleep(100 * time.Millisecond)
	select {
	case err := <-errs:
		t.Fatalf("unexpected notification without a change: %v", err)
	default:
	}

	// Saving the same broken config again is another failed reload and must
	// be reported again, so the error counter does not undercount.
	later := time.Now().Add(time.Minute)
	testutil.Require(t, os.Chtimes(dash, later, later) == nil)
	select {
	case <-errs:
	case <-time.After(2 * time.Second):
		t.Fatal("repeated failure not notified")
	}
}

func discoveredItem(id, title string) DiscoveredTile {
	return DiscoveredTile{Ref: ObjectRef{Provider: ProviderDocker, Kind: "container", Name: id},
		ID: id, Title: title, Href: "https://" + id + ".home.example"}
}

func TestSetDiscoveredNotifies(t *testing.T) {
	dir := newDir(t)
	s, err := NewStore(dir)
	testutil.Require(t, err == nil, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan *Config, 4)
	started := make(chan struct{})
	go s.Watch(ctx, time.Hour, func(c *Config) { changed <- c }, nil)
	go func() {
		// Watch registers onChange before its first tick; wait for it.
		for !s.hasOnChange() {
			time.Sleep(time.Millisecond)
		}
		close(started)
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Watch never registered onChange")
	}

	s.SetDiscovered([]DiscoveredTile{discoveredItem("one", "One"), discoveredItem("one", "Dup"), discoveredItem("two", "Two")})
	select {
	case got := <-changed:
		testutil.Eq(t, got.Pages[0].Groups[0].Name, "Discovered")
		testutil.Eq(t, titles(got.Pages[0].Groups[0]), []string{"Two"})
	case <-time.After(2 * time.Second):
		t.Fatal("no change notification")
	}
	c, err := s.Current()
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, titles(c.Pages[0].Groups[0]), []string{"Two"})
	st := s.DiscoveryStatus()
	testutil.Eq(t, len(st), 3)
	testutil.Eq(t, st[0].State, "skipped")
	testutil.Eq(t, st[2].State, "tile")
}

func TestFileReloadKeepsDiscovered(t *testing.T) {
	dir := newDir(t)
	s, err := NewStore(dir)
	testutil.Require(t, err == nil, err)
	s.SetDiscovered([]DiscoveredTile{discoveredItem("one", "One")})
	c, _ := s.Current()
	testutil.Eq(t, titles(c.Pages[0].Groups[0]), []string{"One"})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan *Config, 4)
	go s.Watch(ctx, 20*time.Millisecond, func(c *Config) { changed <- c }, nil)
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), `pages:
  - name: Neu
    groups:
      - name: Discovered
        tiles:
          - { id: mine, title: Mine, widget: link, href: "https://mine.home.example" }
`)
	select {
	case got := <-changed:
		testutil.Eq(t, got.Pages[0].Name, "Neu")
		testutil.Eq(t, titles(got.Pages[0].Groups[0]), []string{"Mine", "One"})
	case <-time.After(2 * time.Second):
		t.Fatal("no change notification")
	}
	c, _ = s.Current()
	testutil.Eq(t, titles(c.Pages[0].Groups[0]), []string{"Mine", "One"})
}

// hasOnChange reports whether Watch has registered its callback.
func (s *Store) hasOnChange() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.onChange != nil
}

func TestSetDiscoveredKeepsLoadError(t *testing.T) {
	dir := newDir(t)
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages: [ {name: X")
	s := OpenStore(dir)
	s.SetDiscovered([]DiscoveredTile{discoveredItem("one", "One")})
	c, err := s.Current()
	testutil.Require(t, c == nil && err != nil, "degraded store changed")
	testutil.Eq(t, len(s.DiscoveryStatus()), 0)
}

func startWatch(t *testing.T, s *Store, onChange func(*Config)) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go s.Watch(ctx, time.Hour, onChange, nil)
	deadline := time.Now().Add(2 * time.Second)
	for !s.hasOnChange() {
		testutil.Require(t, time.Now().Before(deadline), "Watch never registered onChange")
		time.Sleep(time.Millisecond)
	}
}

func TestSetDiscoveredFromOnChange(t *testing.T) {
	s, err := NewStore(newDir(t))
	testutil.Require(t, err == nil, err)
	got := make(chan []string, 4)
	var calls int
	startWatch(t, s, func(c *Config) {
		calls++
		var ts []string
		if len(c.Pages[0].Groups) > 0 {
			ts = titles(c.Pages[0].Groups[0])
		}
		got <- ts
		if calls == 1 {
			s.SetDiscovered([]DiscoveredTile{discoveredItem("two", "Two")}) // must not deadlock
		}
	})
	done := make(chan struct{})
	go func() { s.SetDiscovered([]DiscoveredTile{discoveredItem("one", "One")}); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("SetDiscovered from onChange deadlocked")
	}
	testutil.Eq(t, <-got, []string{"One"})
	testutil.Eq(t, <-got, []string{"Two"})
	c, _ := s.Current()
	testutil.Eq(t, titles(c.Pages[0].Groups[0]), []string{"Two"})
}

func TestDiscoveryLogsOncePerChange(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	s, err := NewStore(newDir(t))
	testutil.Require(t, err == nil, err)
	bad := DiscoveredTile{Ref: ObjectRef{Provider: ProviderDocker, Kind: "container", Name: "bad"}, ID: "bad", Title: "Bad", Template: "no-such"}
	items := []DiscoveredTile{bad, discoveredItem("one", "One")}
	s.SetDiscovered(items)
	s.SetDiscovered(items)
	s.SetDiscovered(append(items, discoveredItem("two", "Two")))
	testutil.Eq(t, strings.Count(buf.String(), "container bad: skipped"), 1)
	s.SetDiscovered(items[1:])
	s.SetDiscovered(items)
	testutil.Eq(t, strings.Count(buf.String(), "container bad: skipped"), 2)
}

func TestSetDiscoveredCopiesItems(t *testing.T) {
	s, err := NewStore(newDir(t))
	testutil.Require(t, err == nil, err)
	d := discoveredItem("one", "One")
	d.Params = map[string]string{"a": "1"}
	d.Check = &Check{HTTP: "https://one.home.example"}
	items := []DiscoveredTile{d}
	s.SetDiscovered(items)
	items[0].Params["a"] = "2"
	items[0].Check.HTTP = "https://evil.example"
	items[0].Title = "Changed"
	s.mu.RLock()
	defer s.mu.RUnlock()
	testutil.Eq(t, s.items[0].Params["a"], "1")
	testutil.Eq(t, s.items[0].Check.HTTP, "https://one.home.example")
	testutil.Eq(t, s.items[0].Title, "One")
}

func TestWatchingAndDiscovered(t *testing.T) {
	dir := newDir(t)
	s, err := NewStore(dir)
	testutil.Require(t, err == nil, err)
	select {
	case <-s.Watching():
		t.Fatal("watching before Watch")
	default:
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan *Config, 4)
	go s.Watch(ctx, time.Hour, func(c *Config) { changed <- c }, nil)
	select {
	case <-s.Watching():
	case <-time.After(2 * time.Second):
		t.Fatal("Watching never closed")
	}
	// After Watching, a published snapshot reaches onChange.
	s.SetDiscovered([]DiscoveredTile{discoveredItem("one", "One")})
	select {
	case c := <-changed:
		testutil.Eq(t, titles(c.Pages[0].Groups[0]), []string{"One"})
	case <-time.After(2 * time.Second):
		t.Fatal("no change notification")
	}
	items, st := s.Discovered()
	testutil.Eq(t, len(items), 1)
	testutil.Eq(t, items[0].ID, "one")
	testutil.Eq(t, len(st), 1)
	testutil.Eq(t, st[0].State, DiscoveredStateTile)
}

func TestPinCheck(t *testing.T) {
	d := DiscoveredTile{HealthRef: "docker:z2m"}
	testutil.Eq(t, *d.PinCheck(), Check{Docker: "z2m"})
	d.HealthRef = "k8s:media/jellyfin"
	testutil.Eq(t, *d.PinCheck(), Check{Kubernetes: "media/jellyfin"})
	d.Check = &Check{HTTP: "https://x.home.example"}
	testutil.Eq(t, *d.PinCheck(), Check{HTTP: "https://x.home.example"})
	d.Check, d.NoCheck = nil, true
	testutil.Eq(t, d.PinCheck(), (*Check)(nil))
}
