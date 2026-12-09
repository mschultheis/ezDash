package registry

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/httpjson"
	"github.com/mschultheis/ezdash/internal/source/influxdb"
	"github.com/mschultheis/ezdash/internal/source/netdata"
	"github.com/mschultheis/ezdash/internal/source/prometheus"
	"github.com/mschultheis/ezdash/internal/source/script"
	"github.com/mschultheis/ezdash/internal/source/zabbix"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestNew(t *testing.T) {
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: "/x"}
	s, err := New(config.SourceConfig{Name: "p", Type: "prometheus", URL: "http://h"}, r)
	testutil.Require(t, err == nil, err)
	c, ok := s.(*prometheus.Client)
	testutil.Require(t, ok, s)
	var _ source.Ranger = c
	r2 := secrets.Resolver{Env: func(k string) (string, bool) { return "tok", k == "EZDASH_SECRET_ZBX" }, Dir: "/x"}
	s, err = New(config.SourceConfig{Name: "z", Type: "zabbix", URL: "http://h", Token: "${EZDASH_SECRET_ZBX}"}, r2)
	testutil.Require(t, err == nil, err)
	zc, ok := s.(*zabbix.Client)
	testutil.Require(t, ok, s)
	var _ source.Ranger = zc
	s, err = New(config.SourceConfig{Name: "d", Type: "netdata", URL: "http://h"}, r)
	testutil.Require(t, err == nil, err)
	nc, ok := s.(*netdata.Client)
	testutil.Require(t, ok, s)
	var _ source.Ranger = nc
	s, err = New(config.SourceConfig{Name: "i", Type: "influxdb", URL: "http://h", Database: "db"}, r)
	testutil.Require(t, err == nil, err)
	ic, ok := s.(*influxdb.Client)
	testutil.Require(t, ok, s)
	var _ source.Ranger = ic
	_, err = New(config.SourceConfig{Name: "n", Type: "nope", URL: "http://h"}, r)
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "nope"), err)
}

func TestRegistryHTTPAndScript(t *testing.T) {
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: "/x"}
	dir := t.TempDir()
	h, err := New(config.SourceConfig{Name: "h", Type: "http", URL: "http://h"}, r)
	testutil.Require(t, err == nil, err)
	_, ok := h.(*httpjson.Client)
	testutil.Require(t, ok, h)
	_, isQ := h.(source.Querier)
	testutil.Require(t, isQ, "http must implement Querier")
	_, isR := h.(source.Ranger)
	testutil.Require(t, !isR, "http must not implement Ranger")

	s, err := New(config.SourceConfig{Name: "s", Type: "script", Script: config.ScriptOptions{Dir: dir, Command: "x.sh"}}, r)
	testutil.Require(t, err == nil, err)
	_, ok = s.(*script.Script)
	testutil.Require(t, ok, s)
	_, isQ = s.(source.Querier)
	testutil.Require(t, isQ, "script must implement Querier")
	_, isR = s.(source.Ranger)
	testutil.Require(t, !isR, "script must not implement Ranger")
}

type closer struct{ closed *atomic.Int32 }

func (closer) Instant(context.Context, string) ([]source.Sample, error) { return nil, nil }
func (c closer) Close() error                                           { c.closed.Add(1); return nil }

func TestCloseAll(t *testing.T) {
	var n atomic.Int32
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: "/x"}
	p, err := New(config.SourceConfig{Name: "p", Type: "prometheus", URL: "http://h"}, r)
	testutil.Require(t, err == nil, err)
	CloseAll(map[string]source.Instant{"a": closer{closed: &n}, "b": closer{closed: &n}, "p": p})
	testutil.Eq(t, n.Load(), int32(2))
	CloseAll(nil)
}
