package main

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source/zabbix"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func client(t *testing.T, srvURL, token string) *zabbix.Client {
	t.Helper()
	r := secrets.Resolver{Env: func(k string) (string, bool) { return token, k == "EZDASH_SECRET_T" }, Dir: "/x"}
	c, err := zabbix.New(config.SourceConfig{Name: "z", Type: "zabbix", URL: srvURL, Token: "${EZDASH_SECRET_T}"}, r)
	testutil.Require(t, err == nil, err)
	return c
}

func TestSmoke(t *testing.T) {
	srv := httptest.NewServer(handler("dev-token"))
	defer srv.Close()
	c := client(t, srv.URL, "dev-token")
	ctx := context.Background()

	s, err := c.Instant(ctx, "nas01:system.cpu.util")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(s) == 1 && s[0].Value != nil && *s[0].Value >= 0, s)

	s, err = c.Instant(ctx, "pve01:net.if.in[\"eth0\"]")
	testutil.Require(t, err == nil && len(s) == 1 && s[0].Value != nil, err, s)

	s, err = c.Instant(ctx, "nas01:system.*")
	testutil.Require(t, err == nil && len(s) == 2, err, s)

	end := time.Now()
	for _, span := range []time.Duration{time.Hour, 72 * time.Hour} {
		ser, err := c.Range(ctx, "nas01:vm.memory.utilization", end.Add(-span), end, time.Minute*5)
		testutil.Require(t, err == nil && len(ser) == 1 && len(ser[0].Points) > 3, err, span)
		for _, p := range ser[0].Points {
			testutil.Require(t, p.V != nil && *p.V >= 0, p)
		}
	}
}

func TestAuth(t *testing.T) {
	srv := httptest.NewServer(handler("dev-token"))
	defer srv.Close()
	_, err := client(t, srv.URL, "wrong").Instant(context.Background(), "nas01:system.cpu.util")
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "Not authorized"), err)
}
