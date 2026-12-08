package engine

import (
	"context"
	"time"

	"github.com/mschultheis/ezdash/internal/metrics"
	"github.com/mschultheis/ezdash/internal/source"
)

// instrumentedQuery runs runQuery and records duration and errors for the
// configured source name.
func instrumentedQuery(ctx context.Context, name string, src source.Instant, q string) (source.Result, error) {
	start := time.Now()
	res, err := runQuery(ctx, src, q)
	observeQuery(name, "instant", start, err)
	return res, err
}

// instrumentedRange runs runRange and records duration and errors for the
// configured source name.
func instrumentedRange(ctx context.Context, name string, r source.Ranger, q string, start, end time.Time, step time.Duration) ([]source.Series, error) {
	t0 := time.Now()
	out, err := runRange(ctx, r, q, start, end, step)
	observeQuery(name, "range", t0, err)
	return out, err
}

func observeQuery(name, kind string, start time.Time, err error) {
	metrics.SourceQueryDuration.Observe(time.Since(start).Seconds(), name, kind)
	if err != nil {
		metrics.SourceQueryErrors.Inc(name, kind)
	}
}
