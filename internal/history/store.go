// Package history is ezDash's embedded time-series store: it records the
// numeric values the engine polls, keeps them crash-safe in one append-only
// file, downsamples old data and answers range queries on a Prometheus-
// compatible grid.
package history

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/source"
)

// ErrLocked is returned by Open when another process holds the store.
var ErrLocked = errors.New("history: file is locked by another process")

// Policy controls how long data is kept and at which resolution.
type Policy struct {
	// Retention is the maximum age of any point.
	Retention time.Duration
	// Raw is how long points are kept at full resolution.
	Raw time.Duration
	// Resolution is the bucket size of downsampled points (whole seconds).
	Resolution time.Duration
}

// Options configure a Store. Zero values select the defaults.
type Options struct {
	Policy       Policy           // zero fields: 7d / 24h / 5m
	FlushEvery   time.Duration    // default 10s
	CompactEvery time.Duration    // default 1h
	MaxSeries    int              // default 5000
	Now          func() time.Time // default time.Now
	Log          *slog.Logger     // default slog.Default()
}

const (
	defaultRetention  = 7 * 24 * time.Hour
	defaultRaw        = 24 * time.Hour
	defaultResolution = 5 * time.Minute
)

// clamp makes a policy usable: zero fields take the defaults, Raw is at least
// 1s and at most Retention, and Resolution (whole seconds, at least 1s) shrinks
// to fit Raw. Retention and Raw are never grown beyond what was configured.
func (p Policy) clamp() Policy {
	if p.Retention == 0 {
		p.Retention = defaultRetention
	}
	if p.Raw == 0 {
		p.Raw = defaultRaw
	}
	if p.Resolution == 0 {
		p.Resolution = defaultResolution
	}
	p.Retention = max(p.Retention, time.Second)
	p.Raw = min(max(p.Raw, time.Second), p.Retention)
	p.Resolution = max(min(p.Resolution, p.Raw).Truncate(time.Second), time.Second)
	return p
}

type pt struct {
	t int64
	v float64
}

type series struct {
	id         uint32
	key        string
	src, query string
	labels     map[string]string
	points     []pt // ascending by t, unique t
}

// put inserts (t, v) in order; an existing point at t is replaced. It
// reports whether the series changed.
func (se *series) put(t int64, v float64) bool {
	n := len(se.points)
	if n == 0 || se.points[n-1].t < t {
		se.points = append(se.points, pt{t, v})
		return true
	}
	i := sort.Search(n, func(i int) bool { return se.points[i].t >= t })
	if se.points[i].t == t {
		if se.points[i].v == v {
			return false
		}
		se.points[i].v = v
		return true
	}
	se.points = append(se.points, pt{})
	copy(se.points[i+1:], se.points[i:])
	se.points[i] = pt{t, v}
	return true
}

// Store is the history store. All methods are safe for concurrent use.
type Store struct {
	path string
	opts Options
	log  *slog.Logger

	mu      sync.RWMutex
	policy  Policy
	series  map[string]*series   // by series key
	byQuery map[string][]*series // by queryKey(src, query)
	nextID  uint32
	pending []byte   // records not yet written to file
	file    *os.File // append handle; nil while the file needs a rewrite
	lock    *os.File
	closed  bool

	limitLogged bool
	keyLogged   bool
	errLogged   map[string]bool
}

// Open opens (or creates) the history file at path: it creates the
// directory (0700), locks the store, loads and compacts the data and opens
// the file for appending. A second Open on the same path fails with
// ErrLocked. Damaged files never fail Open; see load.
func Open(path string, o Options) (*Store, error) {
	if o.FlushEvery <= 0 {
		o.FlushEvery = 10 * time.Second
	}
	if o.CompactEvery <= 0 {
		o.CompactEvery = time.Hour
	}
	if o.MaxSeries <= 0 {
		o.MaxSeries = 5000
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("history: %w", err)
	}
	lk, err := lockFile(path + ".lock")
	if err != nil {
		return nil, err
	}
	s := &Store{
		path:      path,
		opts:      o,
		log:       o.Log,
		policy:    o.Policy.clamp(),
		series:    map[string]*series{},
		byQuery:   map[string][]*series{},
		nextID:    1,
		lock:      lk,
		errLogged: map[string]bool{},
	}
	if err := s.load(); err != nil {
		_ = lk.Close()
		return nil, err
	}
	// On error (logged) the store runs from memory; the next compaction retries.
	_ = s.Compact()
	return s, nil
}

// addSeries registers a new series. Caller holds mu (or owns s exclusively).
func (s *Store) addSeries(key, src, query string, labels map[string]string) *series {
	se := &series{id: s.nextID, key: key, src: src, query: query, labels: labels}
	s.nextID++
	s.series[key] = se
	qk := queryKey(src, query)
	s.byQuery[qk] = append(s.byQuery[qk], se)
	return se
}

// Record stores the numeric values of res as observed at time at: one point
// per sample with a value, plus every point of res.Points[i] (attributed to
// the labels of res.Samples[i]). Points outside the retention, later than
// now + max(Resolution, 1m) (e.g. milliseconds sent as seconds), nil and
// non-finite values are dropped; a point for an existing second replaces it.
func (s *Store) Record(src, query string, at time.Time, res source.Result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	lo, hi := s.window(s.opts.Now().Unix())
	for i, sm := range res.Samples {
		var se *series
		tried := false // the series lookup (and a rejection) is done once per sample
		get := func() *series {
			if !tried {
				tried = true
				se = s.seriesFor(src, query, sm.Labels)
			}
			return se
		}
		if sm.Value != nil {
			s.add(get, at.Unix(), *sm.Value, lo, hi)
		}
		if i < len(res.Points) {
			for _, p := range res.Points[i] {
				if p.V != nil {
					s.add(get, p.T, *p.V, lo, hi)
				}
			}
		}
	}
}

// window returns the accepted point range [lo, hi] at now: the retention
// back, and max(Resolution, 1m) of clock skew ahead. Caller holds mu.
func (s *Store) window(now int64) (lo, hi int64) {
	return now - int64(s.policy.Retention/time.Second), now + int64(max(s.policy.Resolution, time.Minute)/time.Second)
}

func (s *Store) add(get func() *series, t int64, v float64, lo, hi int64) {
	if t < lo || t > hi || math.IsNaN(v) || math.IsInf(v, 0) {
		return
	}
	se := get()
	if se == nil || !se.put(t, v) {
		return
	}
	if s.file != nil {
		s.pending = appendPointRecord(s.pending, se.id, t, v)
	}
}

// maxKeyLen bounds an encoded series key, far below the file's maxPayload,
// so no single series can produce a record that a reload rejects.
const maxKeyLen = 4 << 10

// seriesFor returns the series for the labels, creating it unless the key
// is too long or the series limit is reached (then nil, logged once each).
func (s *Store) seriesFor(src, query string, labels map[string]string) *series {
	key := seriesKey(src, query, labels)
	if se := s.series[key]; se != nil {
		return se
	}
	if len(key) > maxKeyLen {
		if !s.keyLogged {
			s.keyLogged = true
			s.log.Warn("history: series key too long, series is not recorded", "limit_bytes", maxKeyLen)
		}
		return nil
	}
	if len(s.series) >= s.opts.MaxSeries {
		if !s.limitLogged {
			s.limitLogged = true
			s.log.Warn("history: series limit reached, new series are not recorded", "limit", s.opts.MaxSeries)
		}
		return nil
	}
	cp := make(map[string]string, len(labels))
	for k, v := range labels {
		cp[k] = v
	}
	se := s.addSeries(key, src, query, cp)
	if s.file != nil {
		s.pending = appendSeriesRecord(s.pending, se.id, key)
	}
	return se
}

// Configure replaces the policy (clamped like in Open). It takes effect for
// new points immediately and for stored points at the next compaction.
func (s *Store) Configure(p Policy) {
	s.mu.Lock()
	s.policy = p.clamp()
	s.mu.Unlock()
}

// flush appends pending records to the file and fsyncs it. On error the file
// is left for the next compaction to rewrite; in-memory data is kept.
func (s *Store) flush() error {
	if s.file == nil || len(s.pending) == 0 {
		s.pending = s.pending[:0]
		return nil
	}
	_, err := s.file.Write(s.pending)
	if err == nil {
		err = s.file.Sync()
	}
	s.pending = s.pending[:0]
	if err != nil {
		_ = s.file.Close()
		s.file = nil
		err = fmt.Errorf("history: flush: %w", err)
		s.logWriteErr(err)
	}
	return err
}

// logWriteErr logs each distinct write error once. Caller holds mu.
func (s *Store) logWriteErr(err error) {
	if !s.errLogged[err.Error()] {
		s.errLogged[err.Error()] = true
		s.log.Error("history: write failed, keeping data in memory until the next compaction", "err", err)
	}
}

// Run flushes every FlushEvery and compacts every CompactEvery until ctx is
// done; then it closes the store and returns.
func (s *Store) Run(ctx context.Context) {
	ft := time.NewTicker(s.opts.FlushEvery)
	defer ft.Stop()
	ct := time.NewTicker(s.opts.CompactEvery)
	defer ct.Stop()
	for {
		select {
		case <-ctx.Done():
			if err := s.Close(); err != nil {
				s.log.Error("history: close", "err", err)
			}
			return
		case <-ft.C:
			s.mu.Lock()
			if !s.closed {
				_ = s.flush()
			}
			s.mu.Unlock()
		case <-ct.C:
			_ = s.Compact() // errors are logged by Compact
		}
	}
}

// Close flushes pending data and releases the file and the lock. Further
// Records are ignored; Range keeps answering from memory.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	err := s.flush()
	if s.file == nil { // an earlier write failed: last chance to persist memory
		if rerr := s.rewrite(); rerr != nil {
			s.logWriteErr(rerr)
			err = errors.Join(err, rerr)
		}
	}
	if s.file != nil {
		err = errors.Join(err, s.file.Close())
		s.file = nil
	}
	return errors.Join(err, s.lock.Close())
}
