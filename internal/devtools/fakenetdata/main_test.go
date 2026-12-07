package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source/netdata"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestSmoke(t *testing.T) {
	srv := httptest.NewServer(handler())
	defer srv.Close()
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: "/x"}
	c, err := netdata.New(config.SourceConfig{Name: "d", Type: "netdata", URL: srv.URL}, r)
	testutil.Require(t, err == nil, err)
	ctx := context.Background()

	s, err := c.Instant(ctx, "system.cpu")
	testutil.Require(t, err == nil && len(s) == 3, err, s)
	s, err = c.Instant(ctx, "sum(system.cpu)")
	testutil.Require(t, err == nil && len(s) == 1 && s[0].Value != nil && *s[0].Value >= 0, err, s)
	s, err = c.Instant(ctx, "net.eth0")
	testutil.Require(t, err == nil && len(s) == 2, err, s)
	for _, x := range s {
		if x.Labels["dimension"] == "sent" {
			testutil.Require(t, x.Value != nil && *x.Value <= 0, "sent is negative", x)
		}
	}

	end := time.Now()
	ser, err := c.Range(ctx, "abs(net.eth0)", end.Add(-time.Hour), end, time.Minute)
	testutil.Require(t, err == nil && len(ser) == 2, err, ser)
	for _, se := range ser {
		testutil.Require(t, len(se.Points) > 30, len(se.Points))
		for _, p := range se.Points {
			testutil.Require(t, p.V != nil && *p.V >= 0, p)
		}
	}
	ser, err = c.Range(ctx, "system.ram{used,free}", end.Add(-time.Hour), end, time.Minute)
	testutil.Require(t, err == nil && len(ser) == 2, err, ser)
}

func TestUnknownChart(t *testing.T) {
	srv := httptest.NewServer(handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/data?chart=nope.chart")
	testutil.Require(t, err == nil, err)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	testutil.Require(t, resp.StatusCode == 404 && strings.Contains(string(b), "Chart is not found: nope.chart"), resp.StatusCode, string(b))
}

func TestPercentageOfAllDimensions(t *testing.T) {
	srv := httptest.NewServer(handler())
	defer srv.Close()
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: "/x"}
	c, err := netdata.New(config.SourceConfig{Name: "d", Type: "netdata", URL: srv.URL}, r)
	testutil.Require(t, err == nil, err)
	ctx := context.Background()
	end := time.Now()

	ser, err := c.Range(ctx, "pct(system.ram{used})", end.Add(-time.Hour), end, time.Minute)
	testutil.Require(t, err == nil && len(ser) == 1 && len(ser[0].Points) > 30, err, ser)
	for _, p := range ser[0].Points {
		testutil.Require(t, p.V != nil && *p.V > 0 && *p.V < 100, p)
	}
	ser, err = c.Range(ctx, "sum(pct(system.ram))", end.Add(-time.Hour), end, time.Minute)
	testutil.Require(t, err == nil && len(ser) == 1, err, ser)
	for _, p := range ser[0].Points {
		testutil.Require(t, p.V != nil && *p.V > 99.9 && *p.V < 100.1, p)
	}
	s, err := c.Instant(ctx, "pct(system.ram{used})")
	testutil.Require(t, err == nil && len(s) == 1 && s[0].Value != nil && *s[0].Value > 0 && *s[0].Value < 100, err, s)
}
