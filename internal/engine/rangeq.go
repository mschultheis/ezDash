package engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
)

// ErrNotFound is returned (possibly wrapped) when a tile does not exist or has
// no graph.
var ErrNotFound = errors.New("tile not found")

// RangeResult is the uPlot data format: Data[0] holds the timestamps (Unix
// seconds), every further column one series of the same length; gaps are nil.
type RangeResult struct {
	Labels []string     `json:"labels"`
	Units  []string     `json:"units"`
	Data   [][]*float64 `json:"data"`
}

type rangeKey struct {
	tile string
	rng  time.Duration
}

type rangeEntry struct {
	at  time.Time
	res RangeResult
}

// Step is the resolution of a range query: about 240 points, whole seconds,
// at least 15s.
func Step(rng time.Duration) time.Duration {
	s := (rng / 240).Round(time.Second)
	if s < 15*time.Second {
		s = 15 * time.Second
	}
	return s
}

// maxRangeCache caps the number of cached range results.
const maxRangeCache = 256

// storeRange inserts an entry after pruning expired ones and evicting the
// oldest entries while at the cap. Caller holds rmu.
func (e *Engine) storeRange(key rangeKey, ent rangeEntry, now time.Time) {
	for k, c := range e.rcache {
		if !now.Before(c.at.Add(Step(k.rng))) {
			delete(e.rcache, k)
		}
	}
	for len(e.rcache) >= maxRangeCache {
		var oldest rangeKey
		var at time.Time
		first := true
		for k, c := range e.rcache {
			if first || c.at.Before(at) {
				oldest, at, first = k, c.at, false
			}
		}
		delete(e.rcache, oldest)
	}
	e.rcache[key] = ent
}

func (e *Engine) dropRangeCache() {
	e.rmu.Lock()
	e.rcache = nil
	e.rgen++
	e.rmu.Unlock()
}

// graphBindings returns the bindings that feed the graph of t, or nil.
func graphBindings(t config.Tile) []config.Binding {
	switch {
	case t.Widget == "timeseries":
		return t.Series
	case t.Widget == "stat" && t.Sparkline && len(t.Values) > 0:
		return t.Values[:1]
	case t.Widget == "list" && t.Sparkline:
		return t.Values
	}
	return nil
}

// TileRange returns the graph data of a tile over the last rng (0 = the tile's
// default). Results are cached per (tile, rng) for one Step; the returned value
// is shared and must not be modified.
func (e *Engine) TileRange(ctx context.Context, tileID string, rng time.Duration) (RangeResult, error) {
	e.rmu.Lock()
	gen := e.rgen // before the snapshot: an Apply in between makes the store a no-op
	e.rmu.Unlock()
	e.mu.Lock()
	t, ok := e.tiles[tileID]
	sources, hist := e.sources, e.history
	e.mu.Unlock()
	if !ok {
		return RangeResult{}, ErrNotFound
	}
	bs := graphBindings(t)
	if len(bs) == 0 {
		return RangeResult{}, fmt.Errorf("tile has no graph: %w", ErrNotFound)
	}
	if rng <= 0 {
		rng = t.Range
	}
	if rng <= 0 {
		rng = time.Hour
	}
	// Quantise to whole minutes (round down, min 1m) so arbitrary caller
	// values cannot create unbounded cache keys.
	if rng = rng.Truncate(time.Minute); rng < time.Minute {
		rng = time.Minute
	}
	step := Step(rng)
	now := e.now()
	key := rangeKey{tileID, rng}

	e.rmu.Lock()
	if c, ok := e.rcache[key]; ok && now.Before(c.at.Add(step)) {
		e.rmu.Unlock()
		return c.res, nil
	}
	e.rmu.Unlock()

	rangers := make([]source.Ranger, len(bs))
	for i, b := range bs {
		src, ok := sources[b.Source]
		if !ok {
			return RangeResult{}, fmt.Errorf("unknown source %q", b.Source)
		}
		r, ok := src.(source.Ranger)
		if !ok && hist != nil {
			r, ok = historyRanger{hist, b.Source}, true
		}
		if !ok {
			return RangeResult{}, errors.New("source does not support history")
		}
		rangers[i] = r
	}

	sec := int64(step / time.Second)
	end := time.Unix(now.Unix()/sec*sec, 0) // aligned to the Unix epoch
	start := end.Add(-rng)
	out := make([][]source.Series, len(bs))
	errs := make([]error, len(bs))
	var wg sync.WaitGroup
	for i, b := range bs {
		wg.Add(1)
		go func(i int, b config.Binding) {
			defer wg.Done()
			out[i], errs[i] = instrumentedRange(ctx, b.Source, rangers[i], b.Query, start, end, step)
		}(i, b)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return RangeResult{}, err
		}
	}

	res := align(bs, out)
	e.rmu.Lock()
	if gen == e.rgen { // skip if Apply invalidated the cache meanwhile
		if e.rcache == nil {
			e.rcache = map[rangeKey]rangeEntry{}
		}
		e.storeRange(key, rangeEntry{at: now, res: res}, now)
	}
	e.rmu.Unlock()
	return res, nil
}

type column struct {
	label, unit string
	vals        map[int64]*float64
}

// align merges all series on the union of their timestamps. A binding that
// returned no series still gets one all-null column (labelled with the
// binding label), so binding order stays stable when each returns one series.
func align(bs []config.Binding, results [][]source.Series) RangeResult {
	var cols []column
	times := map[int64]struct{}{}
	for i, b := range bs {
		ss := results[i]
		var cs []column
		for _, s := range ss {
			c := column{label: columnLabel(b.Label, s.Labels, len(ss) > 1), unit: b.Unit, vals: make(map[int64]*float64, len(s.Points))}
			for _, p := range s.Points {
				c.vals[p.T] = p.V
				times[p.T] = struct{}{}
			}
			cs = append(cs, c)
		}
		if len(ss) == 0 {
			cs = append(cs, column{label: b.Label, unit: b.Unit})
		}
		sort.SliceStable(cs, func(a, b int) bool { return cs[a].label < cs[b].label })
		cols = append(cols, cs...)
	}
	ts := make([]int64, 0, len(times))
	for t := range times {
		ts = append(ts, t)
	}
	sort.Slice(ts, func(a, b int) bool { return ts[a] < ts[b] })

	res := RangeResult{Labels: []string{}, Units: []string{}, Data: [][]*float64{make([]*float64, len(ts))}}
	for i, t := range ts {
		v := float64(t)
		res.Data[0][i] = &v
	}
	for _, c := range cols {
		res.Labels = append(res.Labels, c.label)
		res.Units = append(res.Units, c.unit)
		col := make([]*float64, len(ts))
		for i, t := range ts {
			col[i] = c.vals[t]
		}
		res.Data = append(res.Data, col)
	}
	return res
}

func labelPairs(m map[string]string) string {
	kv := make([]string, 0, len(m))
	for k, v := range m {
		kv = append(kv, k+"="+v)
	}
	sort.Strings(kv)
	return strings.Join(kv, ",")
}
