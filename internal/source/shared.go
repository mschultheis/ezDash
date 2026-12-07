package source

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
)

// DefaultReuse is how long a fetched response is shared between callers:
// several values read from one response cost one fetch per tick.
const DefaultReuse = 2 * time.Second

// maxSharedKeys bounds the number of cached keys; the oldest are dropped.
const maxSharedKeys = 64

type sharedEntry[T any] struct {
	done chan struct{} // closed when val/err are set
	val  T
	err  error
	at   time.Time // completion time
	seq  uint64    // creation order, for eviction
}

// Shared deduplicates concurrent fetches per key and reuses a result (errors
// included) younger than the reuse window.
type Shared[T any] struct {
	reuse time.Duration
	now   func() time.Time
	fetch func(ctx context.Context, key string) (T, error)

	mu      sync.Mutex
	entries map[string]*sharedEntry[T]
	seq     uint64
}

// NewShared creates a Shared. now is the clock (injectable for tests).
func NewShared[T any](reuse time.Duration, now func() time.Time, fetch func(ctx context.Context, key string) (T, error)) *Shared[T] {
	return &Shared[T]{reuse: reuse, now: now, fetch: fetch, entries: map[string]*sharedEntry[T]{}}
}

// Get returns the result for key, sharing an in-flight or recent fetch. If ctx
// is cancelled while waiting, only this caller returns (with ctx.Err()); the
// fetch continues for the others. The fetch runs with the first caller's
// context detached from its cancellation; the source applies its own timeout.
func (s *Shared[T]) Get(ctx context.Context, key string) (T, error) {
	s.mu.Lock()
	e, ok := s.entries[key]
	if ok {
		select {
		case <-e.done:
			if s.now().Sub(e.at) >= s.reuse {
				ok = false
			}
		default: // in flight
		}
	}
	if !ok {
		s.seq++
		e = &sharedEntry[T]{done: make(chan struct{}), seq: s.seq}
		s.entries[key] = e
		s.evictLocked()
		go s.run(context.WithoutCancel(ctx), key, e)
	}
	s.mu.Unlock()

	select {
	case <-e.done:
		return e.val, e.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

func (s *Shared[T]) run(ctx context.Context, key string, e *sharedEntry[T]) {
	defer s.finish(e)
	defer func() {
		if r := recover(); r != nil {
			slog.Error("panic in source fetch", "panic", r, "stack", string(debug.Stack()))
			var zero T
			e.val, e.err = zero, errors.New("internal error in source")
		}
	}()
	e.val, e.err = s.fetch(ctx, key)
}

func (s *Shared[T]) finish(e *sharedEntry[T]) {
	s.mu.Lock()
	e.at = s.now()
	s.mu.Unlock()
	close(e.done)
}

// evictLocked drops the oldest entries beyond maxSharedKeys.
func (s *Shared[T]) evictLocked() {
	for len(s.entries) > maxSharedKeys {
		var oldestKey string
		var oldest uint64
		first := true
		for k, e := range s.entries {
			if first || e.seq < oldest {
				oldestKey, oldest, first = k, e.seq, false
			}
		}
		delete(s.entries, oldestKey)
	}
}
