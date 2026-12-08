package secrets

import (
	"sort"
	"sync"
)

// seenSet is a concurrency-safe set of resolved secret values.
type seenSet struct {
	mu sync.Mutex
	m  map[string]struct{}
}

func (s *seenSet) add(v string) {
	if s == nil || v == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]struct{}{}
	}
	s.m[v] = struct{}{}
}

func (s *seenSet) list() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.m))
	for v := range s.m {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// processSeen collects the values resolved by every Resolver made with
// FromEnv, so the process logger can redact ${file:...} secrets it could not
// know at start.
var processSeen = &seenSet{}

// Seen returns the values this Resolver (and every copy of it) has expanded
// so far. A zero Resolver records nothing.
func (r Resolver) Seen() []string { return r.seen.list() }

// ProcessSeen returns the values expanded so far by any Resolver made with
// FromEnv.
func ProcessSeen() []string { return processSeen.list() }
