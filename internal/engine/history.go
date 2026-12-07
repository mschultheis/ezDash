package engine

import (
	"context"
	"time"

	"github.com/mschultheis/ezdash/internal/source"
)

// History stores polled values of sources without their own range queries
// and answers range queries for them.
type History interface {
	Record(src, query string, at time.Time, res source.Result)
	Range(src, query string, start, end time.Time, step time.Duration) []source.Series
}

// SetHistory sets the history backend; nil turns history off.
func (e *Engine) SetHistory(h History) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.history = h
	e.dropRangeCache()
}

// record stores every successful result of a source without its own range
// queries in h. It is called without holding mu so a slow disk never blocks
// Snapshot or Subscribe.
func record(h History, sources map[string]source.Instant, results map[queryKey]*queryResult, at time.Time) {
	if h == nil {
		return
	}
	for k, r := range results {
		if r.err != nil {
			continue
		}
		src, ok := sources[k.source]
		if !ok {
			continue
		}
		if _, ranger := src.(source.Ranger); ranger {
			continue
		}
		h.Record(k.source, k.query, at, r.res)
	}
}

// historyRanger answers range queries of one source from the history.
type historyRanger struct {
	h   History
	src string
}

func (r historyRanger) Range(_ context.Context, query string, start, end time.Time, step time.Duration) ([]source.Series, error) {
	return r.h.Range(r.src, query, start, end, step), nil
}
