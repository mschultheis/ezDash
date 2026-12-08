package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestMetricsRoute(t *testing.T) {
	cfgWith := func(m config.Metrics) fakeStore {
		c := testConfig()
		c.Settings.Metrics = m
		return fakeStore{cfg: c}
	}
	type tc struct {
		name    string
		m       config.Metrics
		auth    *config.AuthConfig // nil: no auth service
		cookie  bool
		headers []string
		want    int
	}
	proxyOnly := &config.AuthConfig{Proxy: loginAuth(false).Proxy}
	cases := []tc{
		{name: "no auth", want: 200},
		{name: "auth mode none", auth: &config.AuthConfig{Mode: "none"}, want: 200},
		{name: "login anonymous", auth: loginAuth(false), want: 401},
		{name: "login valid session", auth: loginAuth(false), cookie: true, want: 200},
		{name: "proxy untrusted peer", auth: proxyOnly, headers: []string{"Remote-User", "alice"}, want: 401},
		{name: "login + public", m: config.Metrics{Public: true}, auth: loginAuth(false), want: 200},
		{name: "disabled", m: config.Metrics{Disabled: true}, want: 404},
		{name: "disabled wins over public", m: config.Metrics{Disabled: true, Public: true}, auth: loginAuth(false), want: 404},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := cfgWith(c.m)
			var h http.Handler = New(newFakeEngine(), st, t.TempDir(), testStatic)
			if c.auth != nil {
				h = newAuthServer(t, st, c.auth)
			}
			var cookie *http.Cookie
			if c.cookie {
				cookie = loginCookie(t, h)
			}
			w := serve(h, "GET", "/metrics", cookie, "", c.headers...)
			testutil.Eq(t, w.Code, c.want)
			if c.want == 200 {
				testutil.Require(t, strings.Contains(w.Body.String(), "ezdash_build_info"), w.Body.String())
				testutil.Eq(t, w.Header().Get("Cache-Control"), "no-store")
			}
			if c.want == 401 {
				testutil.Eq(t, strings.TrimSpace(w.Body.String()), `{"error":"login required"}`)
			}
		})
	}
}

func TestMetricsRouteTrustedProxyPeer(t *testing.T) {
	st := fakeStore{cfg: testConfig()}
	h := newAuthServer(t, st, &config.AuthConfig{Proxy: loginAuth(false).Proxy})
	r := newReq("GET", "/metrics", "10.1.2.3:4000", "Remote-User", "alice")
	w := record(h, r)
	testutil.Eq(t, w.Code, 200)
	testutil.Require(t, strings.Contains(w.Body.String(), "ezdash_build_info"), "no build info")
}

func TestMetricsRouteDegradedConfig(t *testing.T) {
	h := New(newFakeEngine(), fakeStore{err: http.ErrNotSupported}, t.TempDir(), testStatic)
	w := serve(h, "GET", "/metrics", nil, "")
	testutil.Eq(t, w.Code, 200)
	testutil.Require(t, strings.Contains(w.Body.String(), "ezdash_build_info"), "not the metrics body: ", w.Body.String())
}

func TestMetricsRouteAuthEdges(t *testing.T) {
	st := fakeStore{cfg: testConfig()}

	// HEAD is routed like GET and must not bypass the check.
	h := newAuthServer(t, st, loginAuth(false))
	testutil.Eq(t, serve(h, "HEAD", "/metrics", nil, "").Code, 401)

	// auth.public_view makes anonymous callers viewers (auth.anonymous), so
	// /metrics is open to them even though metrics.public is false.
	h = newAuthServer(t, st, loginAuth(true))
	w := serve(h, "GET", "/metrics", nil, "")
	testutil.Eq(t, w.Code, 200)
	testutil.Require(t, strings.Contains(w.Body.String(), "ezdash_build_info"), "no build info")

	// Degraded config and unknown auth settings fail closed.
	h = newAuthServer(t, fakeStore{err: http.ErrNotSupported}, nil)
	testutil.Eq(t, serve(h, "GET", "/metrics", nil, "").Code, 401)
}

func TestMetricsHandler(t *testing.T) {
	c := testConfig()
	h := MetricsHandler(fakeStore{cfg: c}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("m")) }))
	testutil.Eq(t, serve(h, "GET", "/metrics", nil, "").Code, 200)
	testutil.Eq(t, serve(h, "GET", "/healthz", nil, "").Code, 200)
	testutil.Eq(t, serve(h, "GET", "/", nil, "").Code, 404)
	testutil.Eq(t, serve(h, "GET", "/api/dashboard", nil, "").Code, 404)
	c.Settings.Metrics.Disabled = true
	testutil.Eq(t, serve(h, "GET", "/metrics", nil, "").Code, 404)
}

func newReq(method, target, remote string, headers ...string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r.RemoteAddr = remote
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	return r
}

func record(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
