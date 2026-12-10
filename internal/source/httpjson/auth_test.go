package httpjson

import (
	"bytes"
	"context"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestBasicAuthSent(t *testing.T) {
	var user, pw string
	var ok bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pw, ok = r.BasicAuth()
		_, _ = w.Write([]byte(`{"n":1}`))
	}))
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL,
		BasicAuth: &config.BasicAuth{User: "key", Password: "${EZDASH_SECRET_P}"}},
		map[string]string{"EZDASH_SECRET_P": "s3cr:et"})
	_, err := c.Query(context.Background(), "$.n")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, ok, "no basic auth sent")
	testutil.Eq(t, user, "key")
	testutil.Eq(t, pw, "s3cr:et")
}

func TestBasicAuthBadReference(t *testing.T) {
	_, err := New(config.SourceConfig{Name: "h", URL: "http://x",
		BasicAuth: &config.BasicAuth{User: "u", Password: "${EZDASH_SECRET_MISSING}"}}, resolver(nil))
	testutil.Require(t, err != nil, "expected error")
	testutil.Require(t, strings.Contains(err.Error(), "basic_auth.password"), err)
}

func TestBasicAuthRedacted(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL,
		BasicAuth: &config.BasicAuth{User: "${EZDASH_SECRET_U}", Password: "${EZDASH_SECRET_P}"}},
		map[string]string{"EZDASH_SECRET_U": "uuser", "EZDASH_SECRET_P": "pw&secret"})
	_, err := c.Query(context.Background(), "$.x")
	testutil.Require(t, err != nil, "error expected")
	out := err.Error() + "\n" + logs.String()
	for _, leak := range []string{"pw&secret", "pw%26secret", "uuser"} {
		testutil.Require(t, !strings.Contains(out, leak), "leaked ", leak, " in ", out)
	}
	// The redaction list covers both values.
	testutil.Eq(t, c.redact("a uuser b pw&secret"), "a *** b ***")
}

func TestBasicAuthEmptyUser(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"n":1}`))
	}))
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL,
		BasicAuth: &config.BasicAuth{Password: "${EZDASH_SECRET_P}"}}, map[string]string{"EZDASH_SECRET_P": "pw"})
	_, err := c.Query(context.Background(), "$.n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, got, "Basic "+base64.StdEncoding.EncodeToString([]byte(":pw")))
}
