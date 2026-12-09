package main

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source/influxdb"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestSmoke(t *testing.T) {
	srv := httptest.NewServer(handler())
	defer srv.Close()
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: "/x"}
	c, err := influxdb.New(config.SourceConfig{Name: "i", Type: "influxdb", URL: srv.URL, Database: "telegraf"}, r)
	testutil.Require(t, err == nil, err)
	ctx := context.Background()

	s, err := c.Instant(ctx, `SELECT mean("usage_idle") FROM "cpu" WHERE "host" = 'nas01' AND $timeFilter GROUP BY time($interval)`)
	testutil.Require(t, err == nil && len(s) == 1 && s[0].Value != nil, err, s)

	s, err = c.Instant(ctx, `SELECT mean("usage_idle") FROM "cpu" WHERE $timeFilter GROUP BY time($interval), "host"`)
	testutil.Require(t, err == nil && len(s) == 2 && s[0].Labels["host"] != "", err, s)

	end := time.Now()
	ser, err := c.Range(ctx, `SELECT mean("used_percent") FROM "mem" WHERE $timeFilter GROUP BY time($interval), "host"`, end.Add(-time.Hour), end, time.Minute)
	testutil.Require(t, err == nil && len(ser) == 2 && len(ser[0].Points) >= 59, err, len(ser), len(ser[0].Points))

	_, err = c.Instant(ctx, `SELECT mean("nope") FROM "cpu" WHERE $timeFilter`)
	testutil.Require(t, err != nil, "unknown field is an error")
	_, err = c.Instant(ctx, `SELECT mean("x") FROM "nothing" WHERE $timeFilter`)
	testutil.Require(t, err != nil, "unknown measurement is no value")
}
