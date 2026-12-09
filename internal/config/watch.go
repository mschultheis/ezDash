package config

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
)

// Store holds the last valid Config, merged with the discovered tiles, and
// the most recent load error. It is safe for concurrent use.
type Store struct {
	dir  string
	last map[string]fileSig // snapshot at last load attempt; only Watch uses it after NewStore

	// pub serializes merging and publishing, so onChange sees configs in
	// the order they were stored.
	pub sync.Mutex

	mu       sync.RWMutex
	file     *Config // last valid config from the files alone
	cfg      *Config // file merged with items
	err      error
	items    []DiscoveredTile
	status   []DiscoveredStatus
	onChange func(*Config) // set by Watch
}

// NewStore loads dir once; it fails if there is no valid initial config.
func NewStore(dir string) (*Store, error) {
	// Snapshot before loading so edits racing with startup are not missed.
	sig := snapshot(dir)
	c, err := Load(dir)
	if err != nil {
		return nil, err
	}
	return &Store{dir: dir, last: sig, file: c, cfg: c}, nil
}

// Current returns the last valid config (with discovered tiles) and the
// error of the latest reload attempt (nil if it succeeded).
func (s *Store) Current() (*Config, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg, s.err
}

// SetDiscovered replaces the discovered tiles, merges them with the last
// valid file config and publishes the result through Watch's onChange.
// Without a valid file config the items are kept for the first one.
func (s *Store) SetDiscovered(items []DiscoveredTile) {
	s.pub.Lock()
	defer s.pub.Unlock()
	s.mu.Lock()
	s.items = slices.Clone(items)
	file := s.file
	s.mu.Unlock()
	if file != nil {
		s.publish(file, false)
	}
}

// DiscoveryStatus returns the merge result of every discovered tile of the
// current config, in the order SetDiscovered received them.
func (s *Store) DiscoveryStatus() []DiscoveredStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.status)
}

// publish merges file with the current items, stores the result and calls
// onChange. reloaded clears the load error. The caller holds s.pub.
func (s *Store) publish(file *Config, reloaded bool) {
	s.mu.RLock()
	items := s.items
	s.mu.RUnlock()
	c, st := file, []DiscoveredStatus(nil)
	if len(items) > 0 {
		c, st = MergeDiscovered(file, s.dir, secrets.FromEnv(), items)
		for _, x := range st {
			if x.State == DiscoveredStateSkipped {
				log.Printf("discovery: %s: skipped: %s", x.Ref, x.Error)
			}
		}
	}
	s.mu.Lock()
	s.file, s.cfg, s.status = file, c, st
	if reloaded {
		s.err = nil
	}
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb(c)
	}
}

type fileSig struct {
	mod  time.Time
	size int64
}

func snapshot(dir string) map[string]fileSig {
	out := map[string]fileSig{}
	files, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
	widgetFiles, _ := filepath.Glob(filepath.Join(dir, "widgets", "*.yaml"))
	files = append(files, widgetFiles...)
	files = append(files, snapshotM5(dir)...)
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil {
			out[f] = fileSig{fi.ModTime(), fi.Size()}
		}
	}
	return out
}

func sameSnapshot(a, b map[string]fileSig) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || !v.mod.Equal(w.mod) || v.size != w.size {
			return false
		}
	}
	return true
}

// Watch polls the *.yaml files in the config dir every `every` and reloads
// when a file changed, was added or removed. A failed reload keeps the old
// config and records the error. onChange (may be nil) is called only after a
// successful reload; onError (may be nil) is called after every failed
// reload, including repeats of the same error, so callers can count failures
// and de-duplicate notifications themselves. Reloads only happen when files
// change, so there is no call per poll. Watch returns when ctx is done.
func (s *Store) Watch(ctx context.Context, every time.Duration, onChange func(*Config), onError func(error)) {
	if every <= 0 {
		every = 2 * time.Second
	}
	s.mu.Lock()
	s.onChange = onChange
	s.mu.Unlock()
	last := s.last
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		cur := snapshot(s.dir)
		if sameSnapshot(last, cur) {
			continue
		}
		last = cur
		c, err := Load(s.dir)
		if err != nil {
			s.mu.Lock()
			s.err = err
			s.mu.Unlock()
			log.Printf("config reload failed, keeping last good config: %v", err)
			if onError != nil {
				onError(err)
			}
			continue
		}
		log.Printf("config reloaded")
		s.pub.Lock()
		s.publish(c, true)
		s.pub.Unlock()
	}
}
