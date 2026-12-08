package metrics

import (
	"strings"
	"sync"
	"testing"
)

func TestLabelNamesRejectColon(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("label name with colon accepted")
		}
	}()
	NewRegistry().Counter("ezdash_ok_total", "x", "a:b")
}

func TestMetricNameAllowsColon(t *testing.T) {
	NewRegistry().Counter("ezdash:rule_total", "x")
}

func TestRetainFirstWithoutLabelsIsNoop(t *testing.T) {
	r := NewRegistry()
	c := r.Counter("ezdash_plain_total", "x")
	c.Inc()
	c.RetainFirst(map[string]bool{})
	if r.Value("ezdash_plain_total") != 1 {
		t.Fatal("unlabelled series dropped")
	}
}

func TestConcurrentScrapeAndUpdate(t *testing.T) {
	r := NewRegistry()
	c := r.Counter("ezdash_c_total", "x", "s")
	g := r.Gauge("ezdash_g", "x", "s")
	h := r.Histogram("ezdash_h_seconds", "x", DurationBuckets, "s")
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				c.Inc("a")
				g.Set(float64(j), "a")
				h.Observe(0.01, "a")
				c.RetainFirst(map[string]bool{"a": true})
			}
		}()
	}
	for i := 0; i < 50; i++ {
		var sb strings.Builder
		if err := r.WriteText(&sb); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
}

func TestEzdashMetricsExposed(t *testing.T) {
	SourceQueryDuration.Observe(0.2, "vm", "instant")
	SourceQueryErrors.Inc("vm", "instant")
	ScriptRuns.Inc("sc", "ok")
	LoginFailures.Inc("rate_limited")
	ConfigReloads.Inc("ok")
	if Value("ezdash_source_query_duration_seconds", "vm", "instant") != 1 ||
		Value("ezdash_source_query_errors_total", "vm", "instant") != 1 ||
		Value("ezdash_script_runs_total", "sc", "ok") != 1 ||
		Value("ezdash_login_failures_total", "rate_limited") != 1 ||
		Value("ezdash_config_reloads_total", "ok") != 1 {
		t.Fatal("values not recorded")
	}
	RetainSources(map[string]bool{"sc": true})
	if Value("ezdash_source_query_errors_total", "vm", "instant") != 0 {
		t.Fatal("removed source kept")
	}
	if Value("ezdash_script_runs_total", "sc", "ok") != 1 {
		t.Fatal("kept source dropped")
	}
	var sb strings.Builder
	_ = Default.WriteText(&sb)
	if !strings.Contains(sb.String(), `ezdash_build_info{version="`) {
		t.Fatalf("no build_info:\n%s", sb.String())
	}
}

func TestRegisterHistory(t *testing.T) {
	if Value("ezdash_history_series") != 0 {
		t.Fatal("expected 0 without history")
	}
	RegisterHistory(func() (int, int, int64) { return 2, 3, 100 })
	if Value("ezdash_history_series") != 2 || Value("ezdash_history_points") != 3 || Value("ezdash_history_file_bytes") != 100 {
		t.Fatal("history gauges wrong")
	}
	RegisterHistory(nil)
	if Value("ezdash_history_points") != 0 {
		t.Fatal("expected 0 after nil")
	}
}
