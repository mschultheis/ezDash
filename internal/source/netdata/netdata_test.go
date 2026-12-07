package netdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func resolver() secrets.Resolver {
	env := map[string]string{"EZDASH_SECRET_T": "n1"}
	return secrets.Resolver{Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, Dir: "/nonexistent"}
}

// serve starts a fake netdata returning status/body and recording the last request.
func serve(t *testing.T, status int, body string, got *http.Request) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = *r
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newClient(t *testing.T, url, token string) *Client {
	c, err := New(config.SourceConfig{Name: "nd", Type: "netdata", URL: url, Token: token}, resolver())
	testutil.Require(t, err == nil, err)
	return c
}

func fp(v float64) *float64 { return &v }

const cpuBody = `{"labels":["time","user","system"],"data":[[1700000010,2.5,1.0]]}`

func TestInstantDims(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, cpuBody, &req)
	s, err := newClient(t, srv.URL, "").Instant(context.Background(), "system.cpu")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s, []source.Sample{
		{Labels: map[string]string{"chart": "system.cpu", "dimension": "user"}, Value: fp(2.5)},
		{Labels: map[string]string{"chart": "system.cpu", "dimension": "system"}, Value: fp(1.0)},
	})
	q := req.URL.Query()
	testutil.Eq(t, req.URL.Path, "/api/v1/data")
	testutil.Eq(t, q.Get("chart"), "system.cpu")
	testutil.Eq(t, q.Get("points"), "1")
	testutil.Eq(t, q.Get("after"), "-10")
	testutil.Eq(t, q.Get("options"), "seconds")
	testutil.Eq(t, q.Get("group"), "average")
	testutil.Eq(t, q.Get("format"), "json")
	_, has := q["dimensions"]
	testutil.Require(t, !has, "dimensions must be absent")
}

func TestInstantSum(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, cpuBody, &req)
	s, err := newClient(t, srv.URL, "").Instant(context.Background(), "sum(system.cpu)")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s, []source.Sample{{Labels: map[string]string{"chart": "system.cpu"}, Value: fp(3.5)}})
}

func TestNullValue(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, `{"labels":["time","a","b"],"data":[[1700000010,null,1]]}`, &req)
	c := newClient(t, srv.URL, "")
	s, err := c.Instant(context.Background(), "x")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(s) == 2 && s[0].Value == nil && s[1].Value != nil && *s[1].Value == 1, s)

	srv2 := serve(t, 200, `{"labels":["time","a","b"],"data":[[1700000010,null,null]]}`, &req)
	s, err = newClient(t, srv2.URL, "").Instant(context.Background(), "sum(x)")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(s) == 1 && s[0].Value == nil, s)
}

func TestAbsAndPct(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, cpuBody, &req)
	c := newClient(t, srv.URL, "")
	_, err := c.Instant(context.Background(), "abs(net.eth0)")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, req.URL.Query().Get("options"), "seconds,abs")
	_, err = c.Instant(context.Background(), "pct(system.ram{used,free})")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, req.URL.Query().Get("options"), "seconds,percentage")
	testutil.Eq(t, req.URL.Query().Get("dimensions"), "used|free")
}

func TestRangeSortedAndSnapped(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, `{"labels":["time","user","system"],"data":[[1219,3,null],[1159,2,2],[1101,1,1]]}`, &req)
	start := time.Unix(1080, 0)
	end := time.Unix(1260, 0)
	s, err := newClient(t, srv.URL, "").Range(context.Background(), "system.cpu", start, end, time.Minute)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s, []source.Series{
		{Labels: map[string]string{"chart": "system.cpu", "dimension": "user"}, Points: []source.Point{{T: 1080, V: fp(1)}, {T: 1140, V: fp(2)}, {T: 1200, V: fp(3)}}},
		{Labels: map[string]string{"chart": "system.cpu", "dimension": "system"}, Points: []source.Point{{T: 1080, V: fp(1)}, {T: 1140, V: fp(2)}, {T: 1200, V: nil}}},
	})
	q := req.URL.Query()
	testutil.Eq(t, q.Get("after"), "1080")
	testutil.Eq(t, q.Get("before"), "1260")
	testutil.Eq(t, q.Get("points"), "3")

	// sum collapses to one series
	s, err = newClient(t, srv.URL, "").Range(context.Background(), "sum(system.cpu)", start, end, time.Minute)
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(s) == 1 && len(s[0].Points) == 3, s)
	testutil.Eq(t, s[0].Labels, map[string]string{"chart": "system.cpu"})
	testutil.Eq(t, s[0].Points[2], source.Point{T: 1200, V: fp(3)})
}

func TestRangePointsMinOne(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, `{"labels":["time"],"data":[]}`, &req)
	_, err := newClient(t, srv.URL, "").Range(context.Background(), "x", time.Unix(100, 0), time.Unix(110, 0), time.Minute)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, req.URL.Query().Get("points"), "1")
}

func TestChartNotFound(t *testing.T) {
	var req http.Request
	srv := serve(t, 404, "Chart is not found: x\n", &req)
	_, err := newClient(t, srv.URL, "").Instant(context.Background(), "x")
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, err.Error(), "netdata: Chart is not found: x")
}

func TestErrorBodyTruncatedAndRedacted(t *testing.T) {
	var req http.Request
	srv := serve(t, 500, "token n1 "+strings.Repeat("x", 500), &req)
	_, err := newClient(t, srv.URL, "${EZDASH_SECRET_T}").Instant(context.Background(), "x")
	testutil.Require(t, err != nil, "expected error")
	testutil.Require(t, !strings.Contains(err.Error(), "n1"), err.Error())
	testutil.Require(t, len(err.Error()) <= len("netdata: ")+200, len(err.Error()))
}

func TestInvalidJSON(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, "<html>", &req)
	_, err := newClient(t, srv.URL, "").Instant(context.Background(), "x")
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, err.Error(), "netdata: invalid JSON response")
}

func TestBearerOptional(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, cpuBody, &req)
	_, err := newClient(t, srv.URL, "").Instant(context.Background(), "x")
	testutil.Require(t, err == nil, err)
	_, has := req.Header["Authorization"]
	testutil.Require(t, !has, "no Authorization expected")
	_, err = newClient(t, srv.URL, "${EZDASH_SECRET_T}").Instant(context.Background(), "x")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, req.Header.Get("Authorization"), "Bearer n1")
}

func TestBadQueryNoRequest(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, cpuBody, &req)
	_, err := newClient(t, srv.URL, "").Instant(context.Background(), "foo(x)")
	testutil.Require(t, err != nil && strings.HasPrefix(err.Error(), "netdata: invalid query"), err)
}
