package main

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery/docker"
)

// The docker provider turns the fake into two tiles and one skipped object.
func TestFakeDockerDiscovery(t *testing.T) {
	srv := httptest.NewServer(handler())
	t.Cleanup(srv.Close)
	p, err := docker.New(config.DockerDiscovery{Enabled: true, Endpoint: "tcp://" + strings.TrimPrefix(srv.URL, "http://")}, false)
	if err != nil {
		t.Fatal(err)
	}
	tiles, issues, err := p.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tiles) != 2 || len(issues) != 1 || issues[0].Ref.Name != "broken" {
		t.Fatalf("tiles %+v issues %+v", tiles, issues)
	}
	h, err := p.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if h["docker:whoami"].Status != "ok" || h["docker:zigbee2mqtt"].Status != "error" {
		t.Errorf("health %+v", h)
	}
}
