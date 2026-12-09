package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
)

func TestStartHealthDisabled(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := startHealth(context.Background(), log, &config.Config{})
	if h.Docker != nil || h.Kubernetes != nil {
		t.Fatalf("health = %+v", h)
	}
	r := h.Run(context.Background(), config.Check{Docker: "x"}, time.Second)
	if r.Detail != "docker discovery is not enabled" {
		t.Errorf("result = %+v", r)
	}
}

func TestStartHealthDocker(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[{"Names":["/z2m"],"State":"running","Status":"Up 1 hour (unhealthy)"}]`)
	}))
	t.Cleanup(srv.Close)
	c := &config.Config{}
	c.Settings.Discovery.Docker = config.DockerDiscovery{Enabled: true,
		Endpoint: "tcp://" + strings.TrimPrefix(srv.URL, "http://"), HealthInterval: time.Hour}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h := startHealth(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), c)
	deadline := time.Now().Add(2 * time.Second)
	for {
		r := h.Run(ctx, config.Check{Docker: "z2m"}, time.Second)
		if r.Status == check.StatusError && strings.HasPrefix(r.Detail, "docker: unhealthy") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("last result %+v", r)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if r := h.Run(ctx, config.Check{Kubernetes: "a/b"}, time.Second); r.Detail != "kubernetes discovery is not enabled" {
		t.Errorf("kubernetes = %+v", r)
	}
}
