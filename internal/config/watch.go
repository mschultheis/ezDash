package config

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store holds the last valid Config and the most recent load error. It is
// safe for concurrent use.
type Store struct {
	dir  string
	last map[string]fileSig // snapshot at last load attempt; only Watch uses it after NewStore

	mu  sync.RWMutex
	cfg *Config
	err error
}

// NewStore loads dir once; it fails if there is no valid initial config.
func NewStore(dir string) (*Store, error) {
	// Snapshot before loading so edits racing with startup are not missed.
	sig := snapshot(dir)
	c, err := Load(dir)
	if err != nil {
		return nil, err
	}
	return &Store{dir: dir, last: sig, cfg: c}, nil
}

// Current returns the last valid config and the error of the latest reload
// attempt (nil if it succeeded).
func (s *Store) Current() (*Config, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg, s.err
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
// successful reload; onError (may be nil) is called after a failed reload
// whose error text differs from the previously recorded error, so open
// dashboards can show it without a notification per poll. Watch returns when
// ctx is done.
func (s *Store) Watch(ctx context.Context, every time.Duration, onChange func(*Config), onError func(error)) {
	if every <= 0 {
		every = 2 * time.Second
	}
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
		s.mu.Lock()
		errChanged := false
		if err != nil {
			errChanged = s.err == nil || s.err.Error() != err.Error()
			s.err = err
		} else {
			s.cfg, s.err = c, nil
		}
		s.mu.Unlock()
		if err != nil {
			log.Printf("config reload failed, keeping last good config: %v", err)
			if errChanged && onError != nil {
				onError(err)
			}
			continue
		}
		log.Printf("config reloaded")
		if onChange != nil {
			onChange(c)
		}
	}
}
