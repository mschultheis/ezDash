package check

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func closedPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.Require(t, err == nil, err)
	addr := l.Addr().String()
	l.Close()
	return addr
}

func status(code int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
	}))
}

func TestHTTPUp(t *testing.T) {
	s := status(200)
	defer s.Close()
	r := Run(context.Background(), config.Check{HTTP: s.URL}, time.Second)
	testutil.Require(t, r.Up, r)
	testutil.Require(t, r.LatencyMs >= 0, r)
}

func TestHTTPAuthCountsUp(t *testing.T) {
	s := status(401)
	defer s.Close()
	testutil.Require(t, Run(context.Background(), config.Check{HTTP: s.URL}, time.Second).Up)
}

func TestHTTPRedirectNotFollowed(t *testing.T) {
	s := status(302)
	defer s.Close()
	testutil.Require(t, Run(context.Background(), config.Check{HTTP: s.URL}, time.Second).Up)
}

func TestHTTP5xxDown(t *testing.T) {
	s := status(503)
	defer s.Close()
	r := Run(context.Background(), config.Check{HTTP: s.URL}, time.Second)
	testutil.Require(t, !r.Up)
	testutil.Eq(t, r.Detail, "HTTP 503")
}

func TestHTTPRefusedDetailRedacted(t *testing.T) {
	addr := closedPort(t)
	r := Run(context.Background(), config.Check{HTTP: "http://user:pw@" + addr + "/"}, time.Second)
	testutil.Require(t, !r.Up)
	testutil.Eq(t, r.Detail, "connection refused")
	testutil.Require(t, !strings.Contains(r.Detail, "pw") && !strings.Contains(r.Detail, "user"), r.Detail)
}

func TestTLSError(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer s.Close()
	r := Run(context.Background(), config.Check{HTTP: s.URL}, time.Second)
	testutil.Require(t, !r.Up)
	testutil.Eq(t, r.Detail, "tls error")
}

func TestTCPUp(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.Require(t, err == nil, err)
	defer l.Close()
	r := Run(context.Background(), config.Check{TCP: l.Addr().String()}, time.Second)
	testutil.Require(t, r.Up, r)
}

func TestTCPRefused(t *testing.T) {
	r := Run(context.Background(), config.Check{TCP: closedPort(t)}, time.Second)
	testutil.Require(t, !r.Up)
	testutil.Eq(t, r.Detail, "connection refused")
}

func TestTimeout(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer s.Close()
	r := Run(context.Background(), config.Check{HTTP: s.URL}, 100*time.Millisecond)
	testutil.Require(t, !r.Up)
	testutil.Eq(t, r.Detail, "timeout")
}

func TestNoCheck(t *testing.T) {
	r := Run(context.Background(), config.Check{}, time.Second)
	testutil.Eq(t, r, Result{Up: false, Detail: "no check configured"})
}

func TestJSONTags(t *testing.T) {
	b, _ := json.Marshal(Result{Up: true, LatencyMs: 3})
	testutil.Eq(t, string(b), `{"up":true,"latencyMs":3}`)
}
