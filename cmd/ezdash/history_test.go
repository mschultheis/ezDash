package main

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/history"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestDataDir(t *testing.T) {
	t.Setenv("EZDASH_DATA_DIR", "/data/x")
	testutil.Eq(t, dataDir("/cfg"), "/data/x")
	t.Setenv("EZDASH_DATA_DIR", "")
	testutil.Eq(t, dataDir("/cfg"), filepath.Join("/cfg", ".data"))
}

func TestOpenHistoryDisabledOrBroken(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))

	testutil.Require(t, openHistory(log, t.TempDir(), config.History{Disabled: true}) == nil, "disabled must give nil")

	// A regular file where the directory should be: cannot be created.
	f := filepath.Join(t.TempDir(), "file")
	testutil.Require(t, os.WriteFile(f, nil, 0o600) == nil, "write")
	testutil.Require(t, openHistory(log, filepath.Join(f, "sub"), config.History{}) == nil, "broken dir must give nil")
	testutil.Require(t, bytes.Contains(buf.Bytes(), []byte("history")), buf.String())

	// Healthy case opens and creates the file.
	dir := filepath.Join(t.TempDir(), "d")
	st := openHistory(log, dir, config.History{Retention: time.Hour})
	testutil.Require(t, st != nil, "open")
	ctx, cancel := ctxCancel()
	wait := startHistory(ctx, st)
	cancel()
	wait()
	_, err := os.Stat(filepath.Join(dir, "history.ezh"))
	testutil.Require(t, err == nil, err)
}

func ctxCancel() (context.Context, context.CancelFunc) {
	return context.WithCancel(context.Background())
}

type fakeCfg struct{ got []history.Policy }

func (f *fakeCfg) Configure(p history.Policy) { f.got = append(f.got, p) }

func TestReloadHistory(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	f := &fakeCfg{}
	c := &config.Config{}
	c.Settings.History = config.History{Retention: 2 * time.Hour, Raw: time.Hour, Resolution: time.Minute}
	reloadHistory(log, f, c)
	testutil.Eq(t, len(f.got), 1)
	testutil.Eq(t, f.got[0], history.Policy{Retention: 2 * time.Hour, Raw: time.Hour, Resolution: time.Minute})

	// Disabling at runtime: no Configure, hint logged once.
	c.Settings.History.Disabled = true
	reloadHistory(log, f, c)
	reloadHistory(log, f, c)
	testutil.Eq(t, len(f.got), 1)
	testutil.Eq(t, bytes.Count(buf.Bytes(), []byte("restart ezdash")), 1)
}
