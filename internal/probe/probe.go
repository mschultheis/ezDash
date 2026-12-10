// Package probe runs the queries of one tile once and records every step
// (login, request, value) for "Test connection" and ezdash check -probe.
package probe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
)

// Timeout bounds one probe of a tile.
const Timeout = 15 * time.Second

// maxResult caps the length of a value step's result.
const maxResult = 120

// Tile runs every value (or series) query of tile tileID in c once and
// returns the trace: the login and request steps the sources record plus
// one value step per binding. Sources are built fresh with build, so no
// cached answer or session of the running dashboard is used, and closed
// afterwards (a login session is logged out).
func Tile(ctx context.Context, c *config.Config, tileID string, build func(config.SourceConfig) (source.Instant, error)) (*source.Trace, error) {
	t, ok := findTile(c, tileID)
	if !ok {
		return nil, fmt.Errorf("unknown tile %q", tileID)
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	tr := &source.Trace{}
	ctx = source.WithTrace(ctx, tr)

	type built struct {
		src source.Instant
		err error
	}
	srcs := map[string]built{}
	defer func() {
		for _, b := range srcs {
			if cl, ok := b.src.(io.Closer); ok {
				_ = cl.Close()
			}
		}
	}()
	for _, b := range bindings(t) {
		bs, ok := srcs[b.Source]
		if !ok {
			if sc, known := c.Sources[b.Source]; known {
				bs.src, bs.err = build(sc)
			} else {
				bs.err = fmt.Errorf("unknown source %q", b.Source)
			}
			srcs[b.Source] = bs
		}
		step := source.TraceStep{Kind: source.StepValue, Label: label(b)}
		start := time.Now()
		var res source.Result
		err := bs.err
		if err == nil {
			res, err = query(ctx, bs.src, b.Query)
		}
		step.DurationMs = time.Since(start).Milliseconds()
		if err != nil {
			var se *source.Error
			if errors.As(err, &se) {
				step.ErrorClass = se.Class
			}
			step.Error = secrets.Redact(err.Error())
		} else {
			step.Result = result(res, b.Unit)
		}
		tr.Add(step)
	}
	return tr, nil
}

func findTile(c *config.Config, id string) (config.Tile, bool) {
	for _, p := range c.Pages {
		for _, g := range p.Groups {
			for _, t := range g.Tiles {
				if t.ID == id {
					return t, true
				}
			}
		}
	}
	return config.Tile{}, false
}

// bindings are the queries the engine polls for t.
func bindings(t config.Tile) []config.Binding {
	if t.Widget == "timeseries" {
		return t.Series
	}
	return t.Values
}

// HasQueries reports whether t has anything to probe.
func HasQueries(t config.Tile) bool { return len(bindings(t)) > 0 }

func label(b config.Binding) string {
	if b.Label != "" {
		return b.Label
	}
	return b.Query
}

// query runs q as an instant query (series of a timeseries tile too: one
// point is enough to test the connection).
func query(ctx context.Context, src source.Instant, q string) (source.Result, error) {
	if qr, ok := src.(source.Querier); ok {
		return qr.Query(ctx, q)
	}
	s, err := src.Instant(ctx, q)
	return source.Result{Samples: s}, err
}

// result describes a query result in a few words.
func result(r source.Result, unit string) string {
	var out string
	switch len(r.Samples) {
	case 0:
		out = "no values"
	case 1:
		out = sample(r, 0, unit)
	default:
		parts := make([]string, 0, 3)
		for i := range min(len(r.Samples), 3) {
			parts = append(parts, sample(r, i, unit))
		}
		out = fmt.Sprintf("%d values: %s", len(r.Samples), strings.Join(parts, ", "))
		if len(r.Samples) > 3 {
			out += ", …"
		}
	}
	if r.Status != "" {
		out += " (status " + r.Status + ")"
	}
	if len(out) > maxResult {
		out = strings.ToValidUTF8(out[:maxResult], "") + "…"
	}
	return out
}

func sample(r source.Result, i int, unit string) string {
	if i < len(r.Texts) && r.Texts[i] != "" {
		return r.Texts[i]
	}
	v := r.Samples[i].Value
	if v == nil {
		return "no value"
	}
	s := strconv.FormatFloat(*v, 'f', -1, 64)
	if unit != "" {
		s += " " + unit
	}
	return s
}
