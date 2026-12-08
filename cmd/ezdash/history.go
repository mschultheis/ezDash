package main

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/engine"
	"github.com/mschultheis/ezdash/internal/history"
	"github.com/mschultheis/ezdash/internal/metrics"
	"github.com/mschultheis/ezdash/internal/secrets"
)

// dataDir returns $EZDASH_DATA_DIR or <configDir>/.data.
func dataDir(configDir string) string {
	return env("EZDASH_DATA_DIR", filepath.Join(configDir, ".data"))
}

func policy(h config.History) history.Policy {
	return history.Policy{Retention: h.Retention, Raw: h.Raw, Resolution: h.Resolution}
}

// openHistory opens the history store in dir. It returns nil when history is
// disabled or the store cannot be opened; the dashboard then runs without it.
func openHistory(log *slog.Logger, dir string, s config.History) *history.Store {
	if s.Disabled {
		log.Info("history disabled")
		return nil
	}
	st, err := history.Open(filepath.Join(dir, "history.ezh"), history.Options{Policy: policy(s), Log: log})
	if err != nil {
		if errors.Is(err, history.ErrLocked) {
			log.Error("history unavailable: another ezdash instance uses this data dir", "dir", dir)
		} else {
			log.Error("history unavailable, running without it", "dir", dir, "err", secrets.Redact(err.Error()))
		}
		return nil
	}
	return st
}

// startHistory runs the store in the background; the returned function waits
// until Run has returned (final flush done) after ctx is cancelled.
func startHistory(ctx context.Context, st *history.Store) (wait func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		st.Run(ctx)
	}()
	return func() { <-done }
}

// policyConfigurer is the part of the store that live reload uses.
type policyConfigurer interface{ Configure(history.Policy) }

// setupHistory opens the store, attaches it to the engine and starts it. The
// returned wait function is safe to call when history is off.
func setupHistory(ctx context.Context, log *slog.Logger, eng *engine.Engine, configDir string, cfg *config.Config) (policyConfigurer, func()) {
	var h config.History
	if cfg != nil {
		h = cfg.Settings.History
	}
	st := openHistory(log, dataDir(configDir), h)
	if st == nil {
		return nil, func() {}
	}
	eng.SetHistory(st)
	metrics.RegisterHistory(func() (int, int, int64) {
		s := st.Stats()
		return s.Series, s.Points, s.FileBytes
	})
	return st, startHistory(ctx, st)
}

// reloadHistory applies a changed policy. Toggling enabled needs a restart.
func reloadHistory(log *slog.Logger, st policyConfigurer, c *config.Config) {
	if c == nil {
		return
	}
	h := c.Settings.History
	if st == nil {
		if !h.Disabled {
			historyToggle.Do(func() { log.Info("history was enabled in the config; restart ezdash to start recording") })
		}
		return
	}
	if h.Disabled {
		historyToggle.Do(func() { log.Info("history was disabled in the config; restart ezdash to stop recording") })
		return
	}
	st.Configure(policy(h))
}

var historyToggle sync.Once
