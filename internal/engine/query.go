package engine

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
)

// runQuery queries src, preferring the rich Querier over Instant.
// A panicking source yields a generic error instead of crashing the server.
func runQuery(ctx context.Context, src source.Instant, q string) (res source.Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("panic in source query", "panic", r, "stack", string(debug.Stack()))
			res, err = source.Result{}, errors.New("internal error in source")
		}
	}()
	if qr, ok := src.(source.Querier); ok {
		return qr.Query(ctx, q)
	}
	samples, err := src.Instant(ctx, q)
	return source.Result{Samples: samples}, err
}

// sampleValue fills v from sample i of res: value, text and the status from
// the thresholds of b, worsened by the status the source reported.
func sampleValue(v *ValueState, b config.Binding, res source.Result, i int) {
	if i >= 0 {
		v.Value = res.Samples[i].Value
		if i < len(res.Texts) {
			v.Text = res.Texts[i]
		}
	}
	v.Status = reported(valueStatus(b, v.Value), res)
}

// reported worsens st by the status a source reported ("" is ignored).
func reported(st string, res source.Result) string {
	if res.Status == "" {
		return st
	}
	return worse(st, res.Status)
}

// joinMessages joins the distinct non-empty messages with "; ".
func joinMessages(msgs []string) string {
	var out []string
	for _, m := range dedup(msgs) {
		if m != "" {
			out = append(out, m)
		}
	}
	return strings.Join(out, "; ")
}

// runRange calls r.Range; a panicking ranger yields a generic error instead
// of crashing the server.
func runRange(ctx context.Context, r source.Ranger, q string, start, end time.Time, step time.Duration) (out []source.Series, err error) {
	defer func() {
		if p := recover(); p != nil {
			slog.Error("panic in source range", "panic", p, "stack", string(debug.Stack()))
			out, err = nil, errors.New("internal error in source")
		}
	}()
	return r.Range(ctx, q, start, end, step)
}
