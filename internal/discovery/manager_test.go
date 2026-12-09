package discovery

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
)

type fakeProvider struct {
	name   string
	tiles  []config.DiscoveredTile
	issues []config.DiscoveryIssue
	err    error
}

func (f *fakeProvider) Name() string { return f.name }
func (f *fakeProvider) List(context.Context) ([]config.DiscoveredTile, []config.DiscoveryIssue, error) {
	return f.tiles, f.issues, f.err
}

type hintErr struct{}

func (hintErr) Error() string { return "forbidden" }
func (hintErr) Hint() string  { return "apply the rbac manifest" }

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

type harness struct {
	m         *Manager
	clock     *clock
	published [][]config.DiscoveredTile
}

func newHarness(ps ...Provider) *harness {
	h := &harness{clock: &clock{t: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)}}
	h.m = NewManager(ps, time.Minute, 10*time.Minute, h.clock.now,
		func(l []config.DiscoveredTile) { h.published = append(h.published, l) })
	return h
}

func tile(id string) config.DiscoveredTile {
	return config.DiscoveredTile{ID: id, Title: id, Params: map[string]string{"k": "v"},
		Ref: config.ObjectRef{Provider: "docker", Kind: "container", Name: id}}
}

func captureLogs(t *testing.T) *syncBuf {
	t.Helper()
	buf := &syncBuf{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return buf
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func TestPublishOnlyOnChange(t *testing.T) {
	p := &fakeProvider{name: "docker", tiles: []config.DiscoveredTile{tile("b"), tile("a")}}
	h := newHarness(p)
	ctx := context.Background()
	h.m.poll(ctx)
	h.m.poll(ctx)
	if len(h.published) != 1 {
		t.Fatalf("published %d times, want 1", len(h.published))
	}
	if got := h.published[0]; len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Errorf("combined = %+v, want sorted a, b", got)
	}
	// A change in the provider's list, even a param, publishes again.
	p.tiles = []config.DiscoveredTile{tile("a"), tile("b")}
	p.tiles[0].Params = map[string]string{"k": "w"}
	h.m.poll(ctx)
	if len(h.published) != 2 {
		t.Fatalf("published %d times after change, want 2", len(h.published))
	}
	// Mutating a published list or the provider's slice must not leak.
	h.published[1][0].Params["k"] = "x"
	p.tiles[0].Params["k"] = "y"
	h.m.poll(ctx)
	if got := h.published[1][0].Params["k"]; got != "x" {
		t.Errorf("published list was modified: %q", got)
	}
	// Removing everything publishes an empty list.
	p.tiles = nil
	h.m.poll(ctx)
	if n := len(h.published); n != 4 || len(h.published[n-1]) != 0 {
		t.Errorf("published = %d lists, last %v", n, h.published[len(h.published)-1])
	}
}

func TestEmptyStartDoesNotPublish(t *testing.T) {
	h := newHarness(&fakeProvider{name: "docker"})
	h.m.poll(context.Background())
	if len(h.published) != 0 {
		t.Errorf("published %d times for an empty snapshot", len(h.published))
	}
}

func TestProvidersCombinedByName(t *testing.T) {
	k := &fakeProvider{name: "kubernetes", tiles: []config.DiscoveredTile{tile("k1")}}
	d := &fakeProvider{name: "docker", tiles: []config.DiscoveredTile{tile("d1")}}
	h := newHarness(k, d)
	h.m.poll(context.Background())
	got := h.published[0]
	if len(got) != 2 || got[0].ID != "d1" || got[1].ID != "k1" {
		t.Errorf("combined = %+v, want docker before kubernetes", got)
	}
}

func TestProviderFailureKeepsSnapshot(t *testing.T) {
	logs := captureLogs(t)
	p := &fakeProvider{name: "kubernetes", tiles: []config.DiscoveredTile{tile("a")}}
	h := newHarness(p)
	ctx := context.Background()
	h.m.poll(ctx)
	okAt := h.clock.t

	p.tiles, p.err = nil, hintErr{}
	h.clock.t = okAt.Add(9 * time.Minute)
	h.m.poll(ctx)
	if len(h.published) != 1 {
		t.Fatalf("published %d times, want 1 (still fresh)", len(h.published))
	}
	st := h.m.Status()[0]
	if st.Error != "forbidden" || !st.LastOK.Equal(okAt) || st.Tiles != 1 {
		t.Errorf("status = %+v", st)
	}

	h.clock.t = okAt.Add(11 * time.Minute)
	h.m.poll(ctx)
	if len(h.published) != 2 {
		t.Fatalf("published %d times, want 2 (stale)", len(h.published))
	}
	got := h.published[1]
	if len(got) != 1 || got[0].ID != "a" || !got[0].Stale {
		t.Errorf("after staleAfter: %+v, want tile a stale", got)
	}
	if h.published[0][0].Stale {
		t.Error("earlier published list was changed to stale")
	}

	// Recovery clears the mark.
	p.tiles, p.err = []config.DiscoveredTile{tile("a")}, nil
	h.m.poll(ctx)
	if got := h.published[len(h.published)-1]; got[0].Stale {
		t.Errorf("tile still stale after recovery")
	}
	if n := strings.Count(logs.String(), "discovery provider failed"); n != 1 {
		t.Errorf("failure logged %d times, want 1", n)
	}
	if !strings.Contains(logs.String(), `hint="apply the rbac manifest"`) {
		t.Errorf("hint missing from log:\n%s", logs.String())
	}
}

func TestIssuesLoggedOnce(t *testing.T) {
	logs := captureLogs(t)
	issue := config.DiscoveryIssue{Ref: config.ObjectRef{Provider: "docker", Kind: "container", Name: "x"},
		Key: "ezdash.param.url", Error: "bad value"}
	p := &fakeProvider{name: "docker", tiles: []config.DiscoveredTile{tile("a")}, issues: []config.DiscoveryIssue{issue}}
	h := newHarness(p)
	ctx := context.Background()
	h.m.poll(ctx)
	h.m.poll(ctx)
	if n := strings.Count(logs.String(), "discovery skipped object"); n != 1 {
		t.Errorf("issue logged %d times, want 1:\n%s", n, logs.String())
	}
	if n := strings.Count(logs.String(), "msg=discovery "); n != 1 {
		t.Errorf("info line logged %d times, want 1 (no change on 2nd poll)", n)
	}
	if !strings.Contains(logs.String(), "objects=2 tiles=1 skipped=1") {
		t.Errorf("counts missing:\n%s", logs.String())
	}
	st := h.m.Status()[0]
	if st.Objects != 2 || st.Tiles != 1 || st.Skipped != 1 || len(st.Issues) != 1 {
		t.Errorf("status = %+v", st)
	}

	// Gone, then back: logged again.
	p.issues = nil
	h.m.poll(ctx)
	p.issues = []config.DiscoveryIssue{issue}
	h.m.poll(ctx)
	if n := strings.Count(logs.String(), "discovery skipped object"); n != 2 {
		t.Errorf("issue logged %d times after reappearing, want 2", n)
	}
}

func TestFailedFirstListHasNoTiles(t *testing.T) {
	p := &fakeProvider{name: "docker", err: errors.New("no socket")}
	h := newHarness(p)
	h.clock.t = h.clock.t.Add(time.Hour)
	h.m.poll(context.Background())
	if len(h.published) != 0 {
		t.Errorf("published %d times", len(h.published))
	}
	if st := h.m.Status()[0]; st.Error != "no socket" || !st.LastOK.IsZero() {
		t.Errorf("status = %+v", st)
	}
}

func TestRunPollsUntilCancelled(t *testing.T) {
	p := &fakeProvider{name: "docker", tiles: []config.DiscoveredTile{tile("a")}}
	got := make(chan struct{}, 1)
	m := NewManager([]Provider{p}, time.Hour, time.Hour, time.Now, func([]config.DiscoveredTile) { got <- struct{}{} })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("no initial publish")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
}
