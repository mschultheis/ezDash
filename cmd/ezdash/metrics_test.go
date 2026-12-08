package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/metrics"
	"github.com/mschultheis/ezdash/internal/server"
	"github.com/mschultheis/ezdash/internal/testutil"
)

type cfgStore struct{ c *config.Config }

func (s cfgStore) Current() (*config.Config, error) { return s.c, nil }

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.Require(t, err == nil, err)
	defer ln.Close()
	return ln.Addr().String()
}

func TestMetricsListener(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	h := server.MetricsHandler(cfgStore{&config.Config{}}, metrics.Default.Handler())
	go func() { done <- metricsListener(ctx, log, addr, h) }()

	status := func(path string) (int, string) {
		var lastErr error
		for i := 0; i < 100; i++ {
			resp, err := http.Get("http://" + addr + path)
			if err == nil {
				defer resp.Body.Close()
				b, _ := io.ReadAll(resp.Body)
				return resp.StatusCode, string(b)
			}
			lastErr = err
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal(lastErr)
		return 0, ""
	}
	code, body := status("/metrics")
	testutil.Eq(t, code, 200)
	testutil.Require(t, strings.Contains(body, "ezdash_build_info"), "no build info")
	code, body = status("/healthz")
	testutil.Eq(t, code, 200)
	testutil.Eq(t, body, "ok")
	code, _ = status("/api/dashboard")
	testutil.Eq(t, code, 404)
	code, _ = status("/")
	testutil.Eq(t, code, 404)

	cancel()
	select {
	case err := <-done:
		testutil.Require(t, err == nil, err)
	case <-time.After(5 * time.Second):
		t.Fatal("listener did not stop")
	}
}

func TestMetricsListenerBadAddr(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	err := metricsListener(context.Background(), log, "not-an-address", http.NotFoundHandler())
	testutil.Require(t, err != nil, "invalid address must fail")
	// occupied address
	ln, lerr := net.Listen("tcp", "127.0.0.1:0")
	testutil.Require(t, lerr == nil, lerr)
	defer ln.Close()
	err = metricsListener(context.Background(), log, ln.Addr().String(), http.NotFoundHandler())
	testutil.Require(t, err != nil, "occupied address must fail")
}
