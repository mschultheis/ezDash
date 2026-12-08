package script

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/metrics"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestScriptMetrics(t *testing.T) {
	ok0 := metrics.Value("ezdash_script_runs_total", "s", "ok")
	to0 := metrics.Value("ezdash_script_runs_total", "s", "timeout")
	er0 := metrics.Value("ezdash_script_runs_total", "s", "error")
	d0 := metrics.Value("ezdash_script_run_duration_seconds", "s")

	s := newScript(t, config.ScriptOptions{Command: "ok.sh"}, 0, nil)
	_, err := s.Query(context.Background(), "used")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, metrics.Value("ezdash_script_runs_total", "s", "ok")-ok0, 1.0)

	pgid := filepath.Join(t.TempDir(), "pgid")
	h := newScript(t, config.ScriptOptions{Command: "hang.sh", Args: []string{pgid}}, 100*time.Millisecond, nil)
	_, err = h.Query(context.Background(), "x")
	testutil.Require(t, err != nil, "expected timeout")
	testutil.Eq(t, metrics.Value("ezdash_script_runs_total", "s", "timeout")-to0, 1.0)

	f := newScript(t, config.ScriptOptions{Command: "exit3.sh"}, 0, nil)
	_, err = f.Query(context.Background(), "x")
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, metrics.Value("ezdash_script_runs_total", "s", "error")-er0, 1.0)
	testutil.Eq(t, metrics.Value("ezdash_script_run_duration_seconds", "s")-d0, 3.0)
}
