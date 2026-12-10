package config

import (
	"context"
	"log"
	"maps"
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

	// pub serializes merging and storing; logged (guarded by pub) holds
	// the logged state per discovered item, so each change logs once.
	pub    sync.Mutex
	logged map[string]string

	mu       sync.RWMutex
	file     *Config // last valid config from the files alone
	cfg      *Config // file merged with items
	err      error
	items    []DiscoveredTile
	status   []DiscoveredStatus
	onChange func(*Config) // set by Watch
	// gen counts stored configs, delivered the last one passed to
	// onChange; delivering is set while one goroutine runs onChange.
	gen, delivered uint64
	delivering     bool
	watching       chan struct{} // closed once Watch has registered onChange
	watchOnce      sync.Once
}

// NewStore loads dir once; it fails if there is no valid initial config.
func NewStore(dir string) (*Store, error) {
	// Snapshot before loading so edits racing with startup are not missed.
	sig := snapshot(dir)
	c, err := Load(dir)
	if err != nil {
		return nil, err
	}
	return &Store{dir: dir, last: sig, file: c, cfg: c, watching: make(chan struct{})}, nil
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
// Without a valid file config the items are kept for the first one. It may
// be called from onChange: the new config is then delivered after that
// callback returns.
func (s *Store) SetDiscovered(items []DiscoveredTile) {
	cp := make([]DiscoveredTile, len(items))
	for i, d := range items {
		d.Params = maps.Clone(d.Params)
		if d.Check != nil {
			ch := *d.Check
			d.Check = &ch
		}
		cp[i] = d
	}
	s.pub.Lock()
	s.mu.Lock()
	s.items = cp
	file := s.file
	s.mu.Unlock()
	if file != nil {
		s.store(file, false)
	}
	s.pub.Unlock()
	s.deliver()
}

// Watching is closed once Watch has registered its onChange callback.
// SetDiscovered calls before that are merged into Current but never reach
// onChange, so a caller that applies Current at startup and then publishes
// discovered tiles must wait for it.
func (s *Store) Watching() <-chan struct{} { return s.watching }

// Discovered returns the discovered tiles last passed to SetDiscovered and
// their merge results (DiscoveryStatus). Both are in the same order; the
// status list is empty while there is no valid file config.
func (s *Store) Discovered() ([]DiscoveredTile, []DiscoveredStatus) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.items), slices.Clone(s.status)
}

// DiscoveryStatus returns the merge result of every discovered tile of the
// current config, in the order SetDiscovered received them.
func (s *Store) DiscoveryStatus() []DiscoveredStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.status)
}

// store merges file with the current items and stores the result as the
// current config; reloaded clears the load error. The caller holds s.pub
// and calls deliver after releasing it.
func (s *Store) store(file *Config, reloaded bool) {
	s.mu.RLock()
	items := s.items
	s.mu.RUnlock()
	c, st := file, []DiscoveredStatus(nil)
	if len(items) > 0 {
		c, st = MergeDiscovered(file, s.dir, secrets.FromEnv(), items)
	}
	s.logChanges(st)
	s.mu.Lock()
	s.file, s.cfg, s.status = file, c, st
	if reloaded {
		s.err = nil
	}
	s.gen++
	s.mu.Unlock()
}

// logChanges logs skipped and overridden items whose state changed since
// the last merge. The caller holds s.pub.
func (s *Store) logChanges(st []DiscoveredStatus) {
	next := make(map[string]string, len(st))
	for _, x := range st {
		if x.State == DiscoveredStateTile {
			continue
		}
		key, val := x.Ref.String()+"\x00"+x.ID, x.State+"\x00"+x.Error
		next[key] = val
		if s.logged[key] == val {
			continue
		}
		if x.State == DiscoveredStateSkipped {
			log.Printf("discovery: %s: skipped: %s", x.Ref, x.Error)
		} else {
			log.Printf("discovery: %s: id %q is defined in dashboard.yaml, discovered tile ignored", x.Ref, x.ID)
		}
	}
	s.logged = next
}

// deliver passes the newest stored config to onChange unless it already
// got it. Only one goroutine runs onChange at a time, so configs arrive in
// store order; intermediate configs stored meanwhile are skipped. onChange
// runs without any Store lock held.
func (s *Store) deliver() {
	s.mu.Lock()
	if s.delivering {
		s.mu.Unlock()
		return
	}
	s.delivering = true
	for s.gen > s.delivered {
		c, cb := s.cfg, s.onChange
		s.delivered = s.gen
		if cb == nil {
			continue
		}
		s.mu.Unlock()
		cb(c)
		s.mu.Lock()
	}
	s.delivering = false
	s.mu.Unlock()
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
// config and records the error. onChange (may be nil) is called after a
// successful reload and after SetDiscovered changed the config, with the
// merged config, never with a Store lock held and never concurrently with
// itself (configs stored while it runs are coalesced into the newest);
// onError (may be nil) is called after every failed
// reload, including repeats of the same error, so callers can count failures
// and de-duplicate notifications themselves. Reloads only happen when files
// change, so there is no call per poll. Watch returns when ctx is done.
func (s *Store) Watch(ctx context.Context, every time.Duration, onChange func(*Config), onError func(error)) {
	if every <= 0 {
		every = 2 * time.Second
	}
	s.mu.Lock()
	s.onChange, s.delivered = onChange, s.gen
	s.mu.Unlock()
	s.watchOnce.Do(func() { close(s.watching) })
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
		s.store(c, true)
		s.pub.Unlock()
		s.deliver()
	}
}
