package engine

import (
	"context"
	"strings"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
)

// runQuery queries src, preferring the rich Querier over Instant.
func runQuery(ctx context.Context, src source.Instant, q string) (source.Result, error) {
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
