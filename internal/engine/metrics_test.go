package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/metrics"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestRunQueryRecordsMetrics(t *testing.T) {
	src := newFake()
	src.fail(errors.New("boom"))
	e, _ := newEngine(t, cfg(stat("a", "vm", "up")), map[string]source.Instant{"vm": src})
	e.tick(context.Background(), iv)
	testutil.Eq(t, metrics.Value("ezdash_source_query_errors_total", "vm", "instant"), 1.0)
	testutil.Eq(t, metrics.Value("ezdash_source_query_duration_seconds", "vm", "instant"), 1.0)
}

func TestInstantSuccessCountsNoError(t *testing.T) {
	src := newFake()
	src.set("up", 1)
	e, _ := newEngine(t, cfg(stat("a", "vmok", "up")), map[string]source.Instant{"vmok": src})
	e.tick(context.Background(), iv)
	testutil.Eq(t, metrics.Value("ezdash_source_query_duration_seconds", "vmok", "instant"), 1.0)
	testutil.Eq(t, metrics.Value("ezdash_source_query_errors_total", "vmok", "instant"), 0.0)
}

func TestRangeRecordsMetrics(t *testing.T) {
	src := newRangeFake()
	src.rerr = errors.New("boom")
	e, _ := newEngine(t, cfg(tsTile("t", config.Binding{Label: "A", Source: "vmr", Query: "a"})),
		map[string]source.Instant{"vmr": src})
	_, err := e.TileRange(context.Background(), "t", 0)
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, metrics.Value("ezdash_source_query_errors_total", "vmr", "range"), 1.0)
	testutil.Eq(t, metrics.Value("ezdash_source_query_duration_seconds", "vmr", "range"), 1.0)
}

func TestApplyDropsRemovedSources(t *testing.T) {
	a, b := newFake(), newFake()
	a.set("q", 1)
	b.set("q", 1)
	srcs := map[string]source.Instant{"keepa": a, "dropb": b}
	e, _ := newEngine(t, cfg(stat("a", "keepa", "q"), stat("b", "dropb", "q")), srcs)
	e.tick(context.Background(), iv)
	var buf bytes.Buffer
	_ = metrics.Default.WriteText(&buf)
	testutil.Require(t, bytes.Contains(buf.Bytes(), []byte(`source="dropb"`)), "dropb missing before")

	e.Apply(cfg(stat("a", "keepa", "q")), map[string]source.Instant{"keepa": a})
	buf.Reset()
	_ = metrics.Default.WriteText(&buf)
	testutil.Require(t, !bytes.Contains(buf.Bytes(), []byte(`source="dropb"`)), "dropb still exposed")
	testutil.Require(t, bytes.Contains(buf.Bytes(), []byte(`source="keepa"`)), "keepa dropped")

}

func TestTileStateErrorClassAndHint(t *testing.T) {
	src := newFake()
	src.fail(fmt.Errorf("wrapped: %w", &source.Error{Class: source.ClassForbidden, Msg: "HTTP 403: token lacks permission", Path: "/api/x"}))
	tile := stat("a", "vmcls", "q")
	tile.Hints = map[string]string{"forbidden": "needs read"}
	e, _ := newEngine(t, cfg(tile), map[string]source.Instant{"vmcls": src})

	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	before := metrics.Value("ezdash_source_errors_total", "forbidden")
	e.tick(context.Background(), iv)
	st := byID(t, e, "a")
	testutil.Eq(t, st.ErrorClass, "forbidden")
	testutil.Eq(t, st.Hint, "needs read")
	testutil.Eq(t, metrics.Value("ezdash_source_errors_total", "forbidden"), before+1)

	e.tick(context.Background(), iv) // same error: no new count, no new log line
	testutil.Eq(t, metrics.Value("ezdash_source_errors_total", "forbidden"), before+1)
	testutil.Eq(t, strings.Count(buf.String(), "source error"), 1)
	testutil.Require(t, strings.Contains(buf.String(), "class=forbidden") && strings.Contains(buf.String(), "path=/api/x"), buf.String())

	src.fail(nil)
	src.set("q", 1)
	e.tick(context.Background(), iv)
	st = byID(t, e, "a")
	testutil.Eq(t, st.ErrorClass, "")
	testutil.Eq(t, st.Hint, "")
	testutil.Eq(t, st.Error, "")
	testutil.Require(t, strings.Contains(buf.String(), "source recovered"), buf.String())
}
