package prometheus

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func resolver(env map[string]string) secrets.Resolver {
	return secrets.Resolver{Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, Dir: "/nonexistent"}
}

func newClient(t *testing.T, url string, h http.Handler, headers map[string]string, timeout time.Duration, env map[string]string) *Client {
	t.Helper()
	c, err := New(config.SourceConfig{Name: "p", Type: "prometheus", URL: url, Headers: headers, Timeout: timeout}, resolver(env))
	testutil.Require(t, err == nil, err)
	return c
}

func serve(t *testing.T, body string) (*httptest.Server, *http.Request) {
	t.Helper()
	var got http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r.Clone(context.Background())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func TestInstantVector(t *testing.T) {
	srv, req := serve(t, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{"device":"wan"},"value":[1765100000,"182.5"]}]}}`)
	c := newClient(t, srv.URL+"/", nil, nil, time.Second, nil)
	q := `rate(x{device="wan"}[5m])`
	s, err := c.Instant(context.Background(), q)
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(s) == 1 && s[0].Value != nil, s)
	testutil.Eq(t, *s[0].Value, 182.5)
	testutil.Eq(t, s[0].Labels, map[string]string{"device": "wan"})
	testutil.Eq(t, req.URL.Path, "/api/v1/query")
	testutil.Eq(t, req.URL.Query().Get("query"), q)
}

func TestPathPrefix(t *testing.T) {
	srv, req := serve(t, `{"status":"success","data":{"resultType":"vector","result":[]}}`)
	c := newClient(t, srv.URL+"/prometheus/", nil, nil, time.Second, nil)
	s, err := c.Instant(context.Background(), "up")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(s), 0)
	testutil.Eq(t, req.URL.Path, "/prometheus/api/v1/query")
}

func TestInstantScalar(t *testing.T) {
	srv, _ := serve(t, `{"status":"success","data":{"resultType":"scalar","result":[1765100000,"3"]}}`)
	c := newClient(t, srv.URL, nil, nil, time.Second, nil)
	s, err := c.Instant(context.Background(), "scalar(x)")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(s) == 1 && s[0].Value != nil && len(s[0].Labels) == 0, s)
	testutil.Eq(t, *s[0].Value, 3.0)
}

func TestNaNAndInf(t *testing.T) {
	srv, _ := serve(t, `{"status":"success","data":{"resultType":"vector","result":[
	{"metric":{"a":"1"},"value":[1,"NaN"]},{"metric":{"a":"2"},"value":[1,"+Inf"]},{"metric":{"a":"3"},"value":[1,"-Inf"]}]}}`)
	c := newClient(t, srv.URL, nil, nil, time.Second, nil)
	s, err := c.Instant(context.Background(), "x")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(s), 3)
	for _, x := range s {
		testutil.Require(t, x.Value == nil, x)
	}
}

func TestRangeMatrix(t *testing.T) {
	srv, req := serve(t, `{"status":"success","data":{"resultType":"matrix","result":[
	{"metric":{"d":"a"},"values":[[100,"1"],[160,"2.5"],[220,"NaN"]]},
	{"metric":{"d":"b"},"values":[[100,"7"]]}]}}`)
	c := newClient(t, srv.URL, nil, nil, time.Second, nil)
	start, end := time.Unix(100, 0), time.Unix(220, 0)
	ss, err := c.Range(context.Background(), `x{a="b"}`, start, end, 60*time.Second)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(ss), 2)
	testutil.Eq(t, ss[0].Labels, map[string]string{"d": "a"})
	testutil.Eq(t, len(ss[0].Points), 3)
	testutil.Eq(t, ss[0].Points[0].T, int64(100))
	testutil.Eq(t, *ss[0].Points[1].V, 2.5)
	testutil.Require(t, ss[0].Points[2].V == nil)
	testutil.Eq(t, *ss[1].Points[0].V, 7.0)
	testutil.Eq(t, req.URL.Path, "/api/v1/query_range")
	q := req.URL.Query()
	testutil.Eq(t, q.Get("query"), `x{a="b"}`)
	testutil.Eq(t, q.Get("start"), "100")
	testutil.Eq(t, q.Get("end"), "220")
	testutil.Eq(t, q.Get("step"), "60")
}

func TestErrorStatus(t *testing.T) {
	srv, _ := serve(t, `{"status":"error","errorType":"bad_data","error":"parse error at char 5"}`)
	c := newClient(t, srv.URL, nil, nil, time.Second, nil)
	_, err := c.Instant(context.Background(), "x")
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "parse error at char 5"), err)
}

func TestHTTPErrorJSONAndPlain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query") == "json" {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"status":"error","error":"bad query"}`))
			return
		}
		w.WriteHeader(502)
		_, _ = w.Write([]byte("<html>secret-body</html>"))
	}))
	defer srv.Close()
	c := newClient(t, srv.URL, nil, nil, time.Second, nil)
	_, err := c.Instant(context.Background(), "json")
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "bad query"), err)
	_, err = c.Instant(context.Background(), "plain")
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "HTTP 502") && !strings.Contains(err.Error(), "secret-body"), err)
}

func TestHeadersExpanded(t *testing.T) {
	srv, req := serve(t, `{"status":"success","data":{"resultType":"vector","result":[]}}`)
	c := newClient(t, srv.URL, nil, map[string]string{"X-API-Key": "${EZDASH_SECRET_K}"}, time.Second, map[string]string{"EZDASH_SECRET_K": "abc"})
	_, err := c.Instant(context.Background(), "x")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, req.Header.Get("X-API-Key"), "abc")
}

func TestNewMissingSecret(t *testing.T) {
	_, err := New(config.SourceConfig{URL: "http://h", Headers: map[string]string{"X": "${EZDASH_SECRET_NOPE}"}}, resolver(nil))
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "EZDASH_SECRET_NOPE"), err)
}

func TestErrorRedacted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj := w.(http.Hijacker)
		conn, _, _ := hj.Hijack()
		_ = conn.Close()
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	u.User = url.UserPassword("u", "pw")
	c := newClient(t, u.String(), nil, map[string]string{"X-API-Key": "${EZDASH_SECRET_K}"}, time.Second, map[string]string{"EZDASH_SECRET_K": "abc"})
	_, err := c.Instant(context.Background(), "x")
	testutil.Require(t, err != nil, "expected error")
	testutil.Require(t, !strings.Contains(err.Error(), "pw") && !strings.Contains(err.Error(), "abc"), err)
}

func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer srv.Close()
	c := newClient(t, srv.URL, nil, nil, 50*time.Millisecond, nil)
	t0 := time.Now()
	_, err := c.Instant(context.Background(), "x")
	testutil.Require(t, err != nil, "expected timeout error")
	testutil.Require(t, time.Since(t0) < 150*time.Millisecond, time.Since(t0))
}

func TestNoRedirectLeak(t *testing.T) {
	var leaked bool
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "" {
			leaked = true
		}
	}))
	defer b.Close()
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, b.URL+"/x", http.StatusFound)
	}))
	defer a.Close()
	c := newClient(t, a.URL, nil, map[string]string{"X-API-Key": "${EZDASH_SECRET_K}"}, time.Second, map[string]string{"EZDASH_SECRET_K": "abc"})
	_, err := c.Instant(context.Background(), "x")
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "HTTP 302"), err)
	testutil.Require(t, !leaked, "header leaked to redirect target")
}

func TestURLSecretRedactedEncoded(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	c := newClient(t, fmt.Sprintf("http://127.0.0.1:%d/p?token=${EZDASH_SECRET_T}", port), nil, nil, time.Second, map[string]string{"EZDASH_SECRET_T": "a b/c"})
	_, err := c.Instant(context.Background(), "x")
	testutil.Require(t, err != nil, "expected error")
	for _, bad := range []string{"a b/c", "a+b%2Fc", "a%20b%2Fc", "a%20b/c"} {
		testutil.Require(t, !strings.Contains(err.Error(), bad), bad, " in ", err)
	}
}

func TestBaseQueryPreserved(t *testing.T) {
	srv, req := serve(t, `{"status":"success","data":{"resultType":"vector","result":[]}}`)
	c := newClient(t, srv.URL+"/api?tenant=x", nil, nil, time.Second, nil)
	_, err := c.Instant(context.Background(), "up")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, req.URL.Query().Get("tenant"), "x")
	testutil.Eq(t, req.URL.Query().Get("query"), "up")
}

// Transport errors must not reveal the host, port or any part of the query:
// they reach unauthenticated viewers via tile state and the range endpoint.
func TestTransportErrorHidesHostAndQuery(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	const q = `sum(rate(node_cpu_seconds_total{instance="secret-host"}[5m]))`
	bad := []string{"127.0.0.1", fmt.Sprint(port), "node_cpu", "secret-host", "rate", "query", "api/v1"}
	check := func(err error, want string) {
		t.Helper()
		testutil.Require(t, err != nil, "expected error")
		for _, b := range bad {
			testutil.Require(t, !strings.Contains(err.Error(), b), b, " in ", err)
		}
		testutil.Eq(t, err.Error(), want)
	}
	c := newClient(t, fmt.Sprintf("http://127.0.0.1:%d", port), nil, nil, time.Second, nil)
	_, err := c.Instant(context.Background(), q)
	check(err, "prometheus: connection refused")
	_, err = c.Range(context.Background(), q, time.Now().Add(-time.Hour), time.Now(), time.Minute)
	check(err, "prometheus: connection refused")

	bad = append(bad, "ezdash-test", "invalid")
	d := newClient(t, "http://ezdash-test.invalid:9090", nil, nil, 5*time.Second, nil)
	_, err = d.Instant(context.Background(), q)
	testutil.Require(t, err != nil, "expected error")
	for _, b := range bad {
		testutil.Require(t, !strings.Contains(err.Error(), b), b, " in ", err)
	}
}

func TestAPIErrorKept(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"status":"error","errorType":"bad_data","error":"parse error at char 5"}`))
	}))
	defer srv.Close()
	c := newClient(t, srv.URL, nil, nil, time.Second, nil)
	_, err := c.Instant(context.Background(), "x(")
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, err.Error(), "prometheus: parse error at char 5")
}

func TestEmptyHeaderNotSent(t *testing.T) {
	srv, req := serve(t, `{"status":"success","data":{"resultType":"vector","result":[]}}`)
	c := newClient(t, srv.URL, nil, map[string]string{"Authorization": "", "X-Keep": "yes"}, 0, nil)
	_, err := c.Instant(context.Background(), "up")
	testutil.Require(t, err == nil, err)
	_, has := req.Header["Authorization"]
	testutil.Require(t, !has, "empty Authorization header was sent")
	testutil.Eq(t, req.Header.Get("X-Keep"), "yes")
}
