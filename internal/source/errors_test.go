package source

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestClassifyStatus(t *testing.T) {
	cases := []struct {
		code        int
		path        string
		class, text string
	}{
		{302, "/x", ClassRedirect, "HTTP 302: redirected (not followed)"},
		{401, "/x", ClassAuth, "HTTP 401: token rejected"},
		{403, "/x", ClassForbidden, "HTTP 403: token lacks permission"},
		{404, "/api/x", ClassNotFound, "HTTP 404 on /api/x"},
		{404, "", ClassNotFound, "HTTP 404"},
		{500, "/x", ClassServer, "HTTP 500"},
		{418, "/x", ClassServer, "HTTP 418"},
	}
	for _, c := range cases {
		e := ClassifyStatus(c.code, c.path)
		testutil.Eq(t, e.Class, c.class)
		testutil.Eq(t, e.Error(), c.text)
		testutil.Eq(t, e.Path, c.path)
	}
}

func TestFormatError(t *testing.T) {
	e := FormatError([]byte("  <html>"))
	testutil.Eq(t, e.Class, ClassFormat)
	testutil.Require(t, strings.Contains(e.Msg, "HTML page"), e.Msg)
	e = FormatError([]byte("plain"))
	testutil.Eq(t, e.Msg, "answer is not JSON")
}

func TestNoValue(t *testing.T) {
	testutil.Eq(t, NoValue("$.a", "").Msg, "$.a matched nothing")
	testutil.Eq(t, NoValue("$.a", "/p").Msg, "$.a matched nothing on /p")
	testutil.Eq(t, NoValue("$.a", "/p").Class, ClassNoValue)
}

func TestClassifyTransport(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	_, err := (&http.Client{}).Do(req)
	testutil.Require(t, err != nil, "TLS error expected")
	e := ClassifyTransport(err)
	testutil.Eq(t, e.Class, ClassTLS)
	testutil.Eq(t, e.Msg, "certificate not trusted")

	l, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.Require(t, err == nil, err)
	addr := l.Addr().String()
	_ = l.Close()
	req, _ = http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+addr, nil)
	_, err = (&http.Client{}).Do(req)
	testutil.Require(t, err != nil, "dial error expected")
	e = ClassifyTransport(err)
	testutil.Eq(t, e.Class, ClassUnreachable)
	testutil.Eq(t, e.Msg, "connection refused")
	testutil.Require(t, !strings.Contains(e.Msg, addr), e.Msg)
}
