package config

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestOpenStoreDegraded(t *testing.T) {
	dir := newDir(t)
	dash := filepath.Join(dir, "dashboard.yaml")
	writeFile(t, dash, "pages: [ {name: X")
	s := OpenStore(dir)
	c, err := s.Current()
	testutil.Require(t, c == nil && err != nil, "expected degraded store, got ", c, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan *Config, 2)
	go s.Watch(ctx, 10*time.Millisecond, func(c *Config) { changed <- c }, nil)

	writeFile(t, dash, pageYAML("Fixed"))
	select {
	case got := <-changed:
		testutil.Eq(t, got.Pages[0].Name, "Fixed")
	case <-time.After(2 * time.Second):
		t.Fatal("onChange not called after repair")
	}
	c, err = s.Current()
	testutil.Require(t, err == nil && c != nil, "expected recovered config, got ", err)
	testutil.Eq(t, c.Pages[0].Name, "Fixed")
}
