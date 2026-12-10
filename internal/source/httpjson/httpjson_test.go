package httpjson

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

var (
	_ source.Instant = (*Client)(nil)
	_ source.Querier = (*Client)(nil)
)

func resolver(env map[string]string) secrets.Resolver {
	return secrets.Resolver{Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, Dir: "/nonexistent"}
}

func newClient(t *testing.T, cfg config.SourceConfig, env map[string]string) *Client {
	t.Helper()
	if cfg.Timeout == 0 {
		cfg.Timeout = time.Second
	}
	c, err := New(cfg, resolver(env))
	testutil.Require(t, err == nil, err)
	return c
}

func serve(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestQueryValueAndText(t *testing.T) {
	srv := serve(t, `{"cpu":12.5,"ver":"1.2.3","up":true,"off":false,"n":null,"num":"7"}`)
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL}, nil)
	ctx := context.Background()

	res, err := c.Query(ctx, "$.cpu")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(res.Samples) == 1 && res.Samples[0].Value != nil, res)
	testutil.Eq(t, *res.Samples[0].Value, 12.5)
	testutil.Eq(t, len(res.Texts), 0)

	res, err = c.Query(ctx, "$.ver")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(res.Samples) == 1, res)
	testutil.Eq(t, res.Samples[0].Value == nil, true)
	testutil.Eq(t, res.Texts, []string{"1.2.3"})

	for q, want := range map[string]float64{"$.up": 1, "$.off": 0, "$.num": 7} {
		res, err = c.Query(ctx, q)
		testutil.Require(t, err == nil && len(res.Samples) == 1 && res.Samples[0].Value != nil, q, err)
		testutil.Eq(t, *res.Samples[0].Value, want)
	}
	res, err = c.Query(ctx, "$.n")
	testutil.Require(t, err == nil && len(res.Samples) == 1, err)
	testutil.Eq(t, res.Samples[0].Value == nil, true)

	_, err = c.Query(ctx, "$.missing")
	var se *source.Error
	testutil.Require(t, errors.As(err, &se) && se.Class == source.ClassNoValue, err)

	s, err := c.Instant(ctx, "$.cpu")
	testutil.Require(t, err == nil && len(s) == 1, err)

	_, err = c.Query(ctx, "$.[")
	testutil.Require(t, err != nil, "parse error expected")
}

func TestSubPath(t *testing.T) {
	var path, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.Path, r.URL.RawQuery
		_, _ = w.Write([]byte(`{"n":3}`))
	}))
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL + "/api"}, nil)
	res, err := c.Query(context.Background(), "/v1/apps?all=1 $.n")
	testutil.Require(t, err == nil && len(res.Samples) == 1, err)
	testutil.Eq(t, *res.Samples[0].Value, 3.0)
	testutil.Eq(t, path, "/api/v1/apps")
	testutil.Eq(t, query, "all=1")
}

func TestSharedFetch(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		time.Sleep(50 * time.Millisecond)
		_, _ = w.Write([]byte(`{"a":1,"b":2}`))
	}))
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL}, nil)
	var wg sync.WaitGroup
	for _, q := range []string{"$.a", "$.b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.Query(context.Background(), q)
			testutil.Eq(t, err == nil, true)
		}()
	}
	wg.Wait()
	testutil.Eq(t, n.Load(), int32(1))
}

func TestByLabels(t *testing.T) {
	srv := serve(t, `{"items":[{"name":"a","cpu":1},{"name":"b","cpu":2}]}`)
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL}, nil)
	res, err := c.Query(context.Background(), "$.items[*].cpu by @.name")
	testutil.Require(t, err == nil && len(res.Samples) == 2, err, res)
	testutil.Eq(t, res.Samples[0].Labels["name"], "a")
	testutil.Eq(t, res.Samples[1].Labels["name"], "b")
	testutil.Eq(t, *res.Samples[1].Value, 2.0)
}

func TestPostBodyAndHeaders(t *testing.T) {
	var method, body, key, ctype string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		method, body, key, ctype = r.Method, string(b), r.Header.Get("X-API-Key"), r.Header.Get("Content-Type")
		_, _ = w.Write([]byte(`{"ok":1}`))
	}))
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{
		Name: "h", URL: srv.URL,
		Headers: map[string]string{"X-API-Key": "${EZDASH_SECRET_K}"},
		HTTP:    config.HTTPOptions{Method: "POST", Body: `{"k":"${EZDASH_SECRET_B}"}`},
	}, map[string]string{"EZDASH_SECRET_K": "kk", "EZDASH_SECRET_B": "bb"})
	_, err := c.Query(context.Background(), "$.ok")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, method, "POST")
	testutil.Eq(t, body, `{"k":"bb"}`)
	testutil.Eq(t, key, "kk")
	testutil.Eq(t, ctype, "application/json")
}

func TestNoRedirect(t *testing.T) {
	var hit atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit.Store(true) }))
	t.Cleanup(target.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL}, nil)
	_, err := c.Query(context.Background(), "$.x")
	testutil.Require(t, err != nil, "error expected")
	testutil.Eq(t, err.Error(), "HTTP 302: redirected (not followed)")
	testutil.Eq(t, hit.Load(), false)
}

func TestErrorsHideBodyAndSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte("secret-token-abc"))
	}))
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL}, nil)
	_, err := c.Query(context.Background(), "$.x")
	testutil.Require(t, err != nil, "error expected")
	testutil.Eq(t, err.Error(), "HTTP 500")
	srv.Close() // now: connection refused

	c = newClient(t, config.SourceConfig{Name: "h", URL: srv.URL + "/?k=${EZDASH_SECRET_K}"}, map[string]string{"EZDASH_SECRET_K": "abc"})
	_, err = c.Query(context.Background(), "$.x")
	testutil.Require(t, err != nil, "error expected")
	testutil.Require(t, errors.As(err, new(*source.Error)) && err.Error() == "connection refused", err)
	testutil.Require(t, !strings.Contains(err.Error(), "abc"), err)
}

func TestTooLargeAndNotJSON(t *testing.T) {
	srv := serve(t, "<html>nope</html>")
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL}, nil)
	_, err := c.Query(context.Background(), "$.x")
	testutil.Require(t, err != nil, "error expected")
	testutil.Eq(t, err.Error(), "answer is not JSON (looks like an HTML page)")

	big := serve(t, `{"x":"`+strings.Repeat("a", 5<<20)+`"}`)
	c = newClient(t, config.SourceConfig{Name: "h", URL: big.URL}, nil)
	_, err = c.Query(context.Background(), "$.x")
	testutil.Require(t, err != nil, "error expected")
	testutil.Eq(t, err.Error(), "http: response too large")
}

func TestNotScalar(t *testing.T) {
	srv := serve(t, `{"o":{"a":1},"l":[1]}`)
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL}, nil)
	_, err := c.Query(context.Background(), "$.o")
	testutil.Require(t, err != nil, "error expected")
	testutil.Eq(t, err.Error(), "value at $.o is not a scalar")
	_, err = c.Query(context.Background(), "$.l")
	testutil.Require(t, err != nil, "error expected")
}

func TestTextRedacted(t *testing.T) {
	srv := serve(t, `{"echo":"key=abc"}`)
	c := newClient(t, config.SourceConfig{
		Name: "h", URL: srv.URL,
		Headers: map[string]string{"X-Key": "${EZDASH_SECRET_K}"},
	}, map[string]string{"EZDASH_SECRET_K": "abc"})
	res, err := c.Query(context.Background(), "$.echo")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, res.Texts, []string{"key=***"})
}

func TestTransportErrorRedactsSecrets(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close() // connection refused; the error text contains the request URL

	const secret = "p@ss/w rd&x"
	for _, tc := range []struct{ name, url string }{
		{"query", srv.URL + "/?k=${EZDASH_SECRET_K}"},
		{"path", srv.URL + "/${EZDASH_SECRET_K}/x"},
	} {
		logs.Reset()
		c := newClient(t, config.SourceConfig{Name: "h", URL: tc.url}, map[string]string{"EZDASH_SECRET_K": secret})
		_, err := c.Query(context.Background(), "$.x")
		testutil.Require(t, err != nil, tc.name, ": error expected")
		out := err.Error() + "\n" + logs.String()
		for _, leak := range []string{secret, "p@ss", "p%40ss", "w%20rd", "w+rd", "%2Fw"} {
			testutil.Require(t, !strings.Contains(out, leak), tc.name, ": leaked ", leak, " in ", out)
		}
		testutil.Require(t, strings.Contains(logs.String(), "***"), tc.name, ": redaction marker missing: ", logs.String())
	}
}

func TestSubPathCannotEscapeHost(t *testing.T) {
	var host, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, path = r.Host, r.URL.Path
		_, _ = w.Write([]byte(`{"n":1}`))
	}))
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL + "/api"}, nil)
	for _, sub := range []string{"//evil.com/x", "/@evil.com"} {
		host, path = "", ""
		_, err := c.Query(context.Background(), sub+" $.n")
		testutil.Require(t, err == nil, sub, ": ", err)
		testutil.Eq(t, host, strings.TrimPrefix(srv.URL, "http://"))
		testutil.Require(t, strings.HasPrefix(path, "/api/"), sub, ": path ", path)
	}
}

func TestSubPathKeepsEscapes(t *testing.T) {
	var raw string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw = r.URL.EscapedPath()
		_, _ = w.Write([]byte(`{"n":1}`))
	}))
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL + "/a%2Fb"}, nil)
	_, err := c.Query(context.Background(), "/x%2Fy/z $.n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, raw, "/a%2Fb/x%2Fy/z")
}

func TestLabelsRedacted(t *testing.T) {
	srv := serve(t, `{"items":[{"name":"key=abc","cpu":1}]}`)
	c := newClient(t, config.SourceConfig{
		Name: "h", URL: srv.URL,
		Headers: map[string]string{"X-Key": "${EZDASH_SECRET_K}"},
	}, map[string]string{"EZDASH_SECRET_K": "abc"})
	res, err := c.Query(context.Background(), "$.items[*].cpu by @.name")
	testutil.Require(t, err == nil && len(res.Samples) == 1, err)
	for _, v := range res.Samples[0].Labels {
		testutil.Require(t, !strings.Contains(v, "abc"), res.Samples[0].Labels)
	}
	testutil.Require(t, len(res.Samples[0].Labels) > 0, "labels expected")
}

func TestErrorClassesNoSecrets(t *testing.T) {
	const token = "tok-s3cret-value"
	status := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }
	}
	body := func(b string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(b)) }
	}
	closed := httptest.NewServer(status(200))
	closed.Close()
	cases := []struct {
		name  string
		srv   *httptest.Server
		query string
		class string
	}{
		{"refused", closed, "$.a", source.ClassUnreachable},
		{"selfsigned", httptest.NewTLSServer(status(200)), "$.a", source.ClassTLS},
		{"302", httptest.NewServer(status(302)), "$.a", source.ClassRedirect},
		{"401", httptest.NewServer(status(401)), "$.a", source.ClassAuth},
		{"403", httptest.NewServer(status(403)), "$.a", source.ClassForbidden},
		{"404", httptest.NewServer(status(404)), "/api/x?key=" + token + " $.a", source.ClassNotFound},
		{"html", httptest.NewServer(body("<html>login</html>")), "$.a", source.ClassFormat},
		{"novalue", httptest.NewServer(body("{}")), "$.a", source.ClassNoValue},
		{"500", httptest.NewServer(status(500)), "$.a", source.ClassServer},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name != "refused" {
				t.Cleanup(tc.srv.Close)
			}
			cfg := config.SourceConfig{Name: "h", URL: tc.srv.URL, Headers: map[string]string{"Authorization": "Bearer ${EZDASH_SECRET_T}"}}
			c := newClient(t, cfg, map[string]string{"EZDASH_SECRET_T": token})
			_, err := c.Query(context.Background(), tc.query)
			var se *source.Error
			testutil.Require(t, errors.As(err, &se), err)
			testutil.Eq(t, se.Class, tc.class)
			host := strings.TrimPrefix(strings.TrimPrefix(tc.srv.URL, "https://"), "http://")
			for _, bad := range []string{host, token, "key=", "127.0.0.1"} {
				testutil.Require(t, !strings.Contains(err.Error(), bad), bad, err)
			}
		})
	}
}

func TestEmptyMultiValuedIsNotAnError(t *testing.T) {
	srv := serve(t, `{"items":[]}`)
	c := newClient(t, config.SourceConfig{Name: "h", URL: srv.URL}, nil)
	for _, q := range []string{"$.items[*]", "$.items[?(@.x == 1)]"} {
		res, err := c.Query(context.Background(), q)
		testutil.Require(t, err == nil, q, err)
		testutil.Eq(t, len(res.Samples), 0)
	}
	res, err := c.Query(context.Background(), "$.items[*] | count")
	testutil.Require(t, err == nil && len(res.Samples) == 1 && res.Samples[0].Value != nil, err)
	testutil.Eq(t, *res.Samples[0].Value, 0.0)
	_, err = c.Query(context.Background(), "$.missing")
	var se *source.Error
	testutil.Require(t, errors.As(err, &se) && se.Class == source.ClassNoValue, err)
}

func TestEmptyHeaderNotSent(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		_, _ = w.Write([]byte(`{"a":1}`))
	}))
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{Name: "h", Type: "http", URL: srv.URL,
		Headers: map[string]string{"Authorization": "  ", "X-Keep": "yes"}}, nil)
	_, err := c.Instant(context.Background(), "$.a")
	testutil.Require(t, err == nil, err)
	_, has := got["Authorization"]
	testutil.Require(t, !has, "empty Authorization header was sent")
	testutil.Eq(t, got.Get("X-Keep"), "yes")
}

func TestPostBodySecretJSONEscaped(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = w.Write([]byte(`{"ok":1}`))
	}))
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{
		Name: "h", URL: srv.URL,
		HTTP: config.HTTPOptions{Method: "POST", Body: `{"k":"${EZDASH_SECRET_B}"}`},
	}, map[string]string{"EZDASH_SECRET_B": `p"w\x`})
	_, err := c.Query(context.Background(), "$.ok")
	testutil.Require(t, err == nil, err)
	var m map[string]string
	testutil.Require(t, json.Unmarshal([]byte(body), &m) == nil, body)
	testutil.Eq(t, m["k"], `p"w\x`)
	testutil.Require(t, !strings.Contains(c.redact(`x p\"w\\x y`), `p\"w\\x`), "escaped form not redacted")
}
