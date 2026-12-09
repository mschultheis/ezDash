package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/metrics"
	"github.com/mschultheis/ezdash/internal/source"
)

// maxCheckTimeout caps the timeout of a reachability check.
const maxCheckTimeout = 10 * time.Second

type queryKey struct{ source, query string }

type queryResult struct {
	res source.Result
	err error
}

// tick polls all tiles with interval iv once: identical (source, query) pairs
// are queried only once, all queries and checks run in parallel and the whole
// tick is bounded by iv so a hung source cannot pile up goroutines.
func (e *Engine) tick(parent context.Context, iv time.Duration) {
	e.mu.Lock()
	var tiles []config.Tile
	for _, id := range e.order {
		if t := e.tiles[id]; polled(t) && interval(t) == iv {
			tiles = append(tiles, t)
		}
	}
	sources := e.sources
	e.mu.Unlock()
	if len(tiles) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(parent, iv)
	defer cancel()

	results := map[queryKey]*queryResult{}
	checks := make([]*check.Result, len(tiles))
	var wg sync.WaitGroup
	for i, t := range tiles {
		for _, b := range bindings(t) {
			k := queryKey{b.Source, b.Query}
			if _, ok := results[k]; ok {
				continue
			}
			r := &queryResult{}
			results[k] = r
			src, ok := sources[b.Source]
			if !ok {
				r.err = fmt.Errorf("unknown source %q", b.Source)
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				r.res, r.err = instrumentedQuery(ctx, k.source, src, k.query)
				if r.err == nil && ctx.Err() != nil {
					r.err = ctx.Err()
				}
			}()
		}
		if t.Check != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res := e.runCheck(ctx, *t.Check, min(maxCheckTimeout, iv))
				checks[i] = &res
			}()
		}
	}
	wg.Wait()
	if parent.Err() != nil {
		return // aborted (shutdown or Apply): results are not meaningful
	}

	e.mu.Lock()
	now := e.now()
	nowMs := now.UnixMilli()
	for i, t := range tiles {
		cur, ok := e.tiles[t.ID]
		if !ok || interval(cur) != iv {
			continue // removed or moved by a concurrent Apply
		}
		if s := evaluate(e.states[t.ID], cur, results, checks[i], nowMs); s != nil {
			e.trackError(cur, s)
			e.publish(s, iv)
		}
	}
	h := e.history
	e.mu.Unlock()
	record(h, sources, results, now)
}

// evaluate builds the new state of tile t from this tick's results. On a
// source error the previous values are kept and the state becomes stale. It
// returns nil if a binding was not queried this tick (a concurrent Apply
// changed the query); the tile is then left as is until the next tick.
func evaluate(old *TileState, t config.Tile, results map[queryKey]*queryResult, chk *check.Result, nowMs int64) *TileState {
	if t.Widget == "list" {
		return evaluateList(old, t, results, chk, nowMs)
	}
	s := &TileState{ID: t.ID, Values: []ValueState{}, Check: chk}
	if old != nil {
		s.Updated = old.Updated
	}
	var errs, msgs []string
	var ei errInfo
	failed, polledOK := false, false
	for i, b := range bindings(t) {
		v := ValueState{Label: b.Label, Unit: b.Unit, Decimals: b.Decimals, Max: b.Max, bind: i}
		r, ok := results[queryKey{b.Source, b.Query}]
		if !ok {
			return nil
		}
		switch {
		case r.err != nil:
			failed = true
			errs = append(errs, r.err.Error())
			ei = firstClass(ei, r.err, b.Source)
			if old != nil && i < len(old.Values) {
				v.Value, v.Text = old.Values[i].Value, old.Values[i].Text
			}
			v.Status = valueStatus(b, v.Value)
		case len(r.res.Samples) == 1:
			polledOK = true
			sampleValue(&v, b, r.res, 0)
		case len(r.res.Samples) > 1 && t.Widget == "stat":
			polledOK = true
			errs = append(errs, fmt.Sprintf("query returned %d series, expected 1", len(r.res.Samples)))
			sampleValue(&v, b, r.res, -1)
		default: // no samples, or several series of a timeseries tile
			polledOK = true
			sampleValue(&v, b, r.res, -1)
			for _, sm := range r.res.Samples { // status: worst series
				v.Status = worse(v.Status, reported(valueStatus(b, sm.Value), r.res))
			}
		}
		if r.err == nil {
			msgs = append(msgs, r.res.Message)
		}
		s.Values = append(s.Values, v)
	}
	s.Stale = failed
	s.Error = strings.Join(dedup(errs), "; ")
	s.setClass(t, ei)
	s.checkClass(t, chk)
	s.Message = joinMessages(msgs)
	if polledOK || (chk != nil && len(bindings(t)) == 0) {
		s.Updated = nowMs
	}
	s.Status = tileStatus(s)
	return s
}

// firstClass keeps the first classified error (errors.As finds a
// *source.Error wrapped by the engine or a source).
func firstClass(cur errInfo, err error, src string) errInfo {
	var se *source.Error
	if cur.class != "" || !errors.As(err, &se) || se.Class == "" {
		return cur
	}
	return errInfo{class: se.Class, path: se.Path, source: src}
}

// setClass records the error class of s and the tile's hint for it.
func (s *TileState) setClass(t config.Tile, ei errInfo) {
	s.errSrc = ei
	s.ErrorClass = ei.class
	s.Hint = t.Hints[ei.class]
}

// checkClass reports a check that could not be answered (e.g. a disabled
// discovery provider, an unknown container) as the tile's error when no
// value failed; the check's own hint wins over the template's.
func (s *TileState) checkClass(t config.Tile, chk *check.Result) {
	if chk == nil || chk.Class == "" || s.Error != "" {
		return
	}
	s.Error = chk.Detail
	s.setClass(t, errInfo{class: chk.Class})
	if chk.Hint != "" {
		s.Hint = chk.Hint
	}
}

// trackError logs one line per change of a tile's (class, message) and counts
// each transition into an error class once. Caller holds mu.
func (e *Engine) trackError(t config.Tile, s *TileState) {
	if s.Error == "" {
		if _, was := e.errSeen[t.ID]; was {
			delete(e.errSeen, t.ID)
			slog.Info("source recovered", "tile", t.ID)
		}
		return
	}
	prev, was := e.errSeen[t.ID]
	cur := errSeen{class: s.ErrorClass, msg: s.Error}
	if was && prev == cur {
		return
	}
	e.errSeen[t.ID] = cur
	if s.ErrorClass != "" && prev.class != s.ErrorClass {
		metrics.SourceErrors.Inc(s.ErrorClass)
	}
	slog.Warn("source error", "tile", t.ID, "template", t.Template, "source", s.errSrc.source,
		"class", s.ErrorClass, "path", s.errSrc.path, "hint", s.Hint, "error", s.Error)
}

func dedup(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
