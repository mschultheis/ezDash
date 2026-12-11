package metrics

import (
	"runtime"
	"sync/atomic"

	"github.com/mschultheis/ezdash/internal/version"
)

// The ezDash metrics, all registered on Default. The source label is always a
// configured source name, so its cardinality is bounded by the configuration.
var (
	SourceQueryDuration = Default.Histogram("ezdash_source_query_duration_seconds",
		"Duration of source queries.", DurationBuckets, "source", "kind")
	SourceQueryErrors = Default.Counter("ezdash_source_query_errors_total",
		"Failed source queries.", "source", "kind")
	SourceErrors = Default.Counter("ezdash_source_errors_total",
		"Tiles entering a source error class (counted per transition, not per poll).", "class")
	ScriptRunDuration = Default.Histogram("ezdash_script_run_duration_seconds",
		"Duration of script runs.", DurationBuckets, "source")
	ScriptRuns = Default.Counter("ezdash_script_runs_total",
		"Script runs by result (ok, error, timeout).", "source", "result")
	LoginFailures = Default.Counter("ezdash_login_failures_total",
		"Failed login attempts by reason (invalid_credentials, kiosk_invalid, rate_limited, oidc_denied, oidc_invalid_state, oidc_invalid_token).", "reason")
	ConfigReloads = Default.Counter("ezdash_config_reloads_total",
		"Configuration reloads by result (ok, error).", "result")
)

type historyFunc func() (series, points int, fileBytes int64)

var historyFn atomic.Pointer[historyFunc]

func history() (int, int, int64) {
	if f := historyFn.Load(); f != nil && *f != nil {
		return (*f)()
	}
	return 0, 0, 0
}

// RegisterHistory sets the function that reports history statistics.
// Registering again replaces it; nil means no history (the gauges report 0).
func RegisterHistory(fn func() (series, points int, fileBytes int64)) {
	f := historyFunc(fn)
	historyFn.Store(&f)
}

// RetainSources drops the series of sources that are not in names.
func RetainSources(names map[string]bool) {
	SourceQueryDuration.RetainFirst(names)
	SourceQueryErrors.RetainFirst(names)
	ScriptRunDuration.RetainFirst(names)
	ScriptRuns.RetainFirst(names)
}

func init() {
	Default.GaugeFunc("ezdash_history_series", "Series held by the history store.",
		func() float64 { s, _, _ := history(); return float64(s) })
	Default.GaugeFunc("ezdash_history_points", "Points held by the history store.",
		func() float64 { _, p, _ := history(); return float64(p) })
	Default.GaugeFunc("ezdash_history_file_bytes", "Size of the history file in bytes.",
		func() float64 { _, _, b := history(); return float64(b) })

	Default.Gauge("ezdash_build_info", "Build information; the value is always 1.",
		"version", "goversion").Set(1, version.String(), runtime.Version())
}
