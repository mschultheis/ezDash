package engine

import (
	"bytes"
	"context"
	"errors"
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
