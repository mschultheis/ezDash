package httpsrc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func resolver(env map[string]string) secrets.Resolver {
	return secrets.Resolver{Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, Dir: "/nonexistent"}
}

var testEnv = map[string]string{"EZDASH_SECRET_A": "a1", "EZDASH_SECRET_T": "t1"}

func TestHeadersAndTokenExpanded(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	c, err := New("zabbix", config.SourceConfig{
		Name: "z", URL: srv.URL, Token: "${EZDASH_SECRET_T}",
		Headers: map[string]string{"X-A": "${EZDASH_SECRET_A}", "X-B": "cfg"},
	}, resolver(testEnv))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Token(), "t1")
	st, body, err := c.Do(context.Background(), http.MethodPost, c.Base, []byte("x"), http.Header{"X-B": {"override"}})
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, st, 200)
	testutil.Eq(t, string(body), "ok")
	testutil.Eq(t, got.Get("X-A"), "a1")
	testutil.Eq(t, got.Get("X-B"), "override")
}

func TestNoRedirect(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer srv.Close()
	c, err := New("netdata", config.SourceConfig{Name: "n", URL: srv.URL}, resolver(nil))
	testutil.Require(t, err == nil, err)
	st, _, err := c.Do(context.Background(), http.MethodGet, c.Base, nil, nil)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, st, 302)
	testutil.Eq(t, hits.Load(), int32(0))
}

func TestTransportErrorShort(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	u, _ := url.Parse(srv.URL)
	srv.Close()
	c, err := New("zabbix", config.SourceConfig{Name: "z", URL: "http://u:pw@" + u.Host, Timeout: time.Second}, resolver(nil))
	testutil.Require(t, err == nil, err)
	_, _, err = c.Do(context.Background(), http.MethodGet, c.Base, nil, nil)
	testutil.Require(t, err != nil, "expected error")
	msg := err.Error()
	testutil.Require(t, strings.HasPrefix(msg, "zabbix: "), msg)
	testutil.Require(t, !strings.Contains(msg, "127.0.0.1") && !strings.Contains(msg, "pw"), msg)
}

func TestRedactRemovesToken(t *testing.T) {
	c, err := New("zabbix", config.SourceConfig{Name: "z", URL: "http://example.invalid", Token: "${EZDASH_SECRET_T}"}, resolver(testEnv))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Redact(errors.New("bad t1 x")).Error(), "bad *** x")
}

func TestBadRefNamesOnlyRef(t *testing.T) {
	_, err := New("zabbix", config.SourceConfig{Name: "z", URL: "http://example.invalid", Token: "${EZDASH_SECRET_MISSING}"}, resolver(nil))
	testutil.Require(t, err != nil, "expected error")
	testutil.Require(t, strings.Contains(err.Error(), "EZDASH_SECRET_MISSING"), err)
}
