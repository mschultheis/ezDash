package influxdb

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
	env := map[string]string{"EZDASH_SECRET_T": "tok-123", "EZDASH_SECRET_U": "carol", "EZDASH_SECRET_P": "pw-456"}
	return secrets.Resolver{Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, Dir: "/nonexistent"}
}

// serve starts a fake influxdb answering every request with status/body and
// recording the last request.
func serve(t *testing.T, status int, body string, got *http.Request) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = *r
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newClient(t *testing.T, cfg config.SourceConfig) *Client {
	cfg.Name, cfg.Type = "influx", "influxdb"
	c, err := New(cfg, resolver())
	testutil.Require(t, err == nil, err)
	return c
}

func fp(v float64) *float64 { return &v }

const twoSeries = `{"results":[{"statement_id":0,"series":[
 {"name":"cpu","tags":{"host":"a"},"columns":["time","mean"],"values":[[1700000000,1.5],[1700000010,2.5],[1700000020,null]]},
 {"name":"cpu","tags":{"host":"b"},"columns":["time","mean"],"values":[[1700000000,null],[1700000010,null]]}]}]}`

func TestInstantLastValue(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, twoSeries, &req)
	c := newClient(t, config.SourceConfig{URL: srv.URL, Database: "telegraf"})
	s, err := c.Instant(context.Background(), `SELECT mean("usage") FROM "cpu" WHERE $timeFilter GROUP BY time($interval), "host"`)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s, []source.Sample{
		{Labels: map[string]string{"host": "a"}, Value: fp(2.5)},
		{Labels: map[string]string{"host": "b"}, Value: nil},
	})
	q := req.URL.Query()
	testutil.Eq(t, req.URL.Path, "/query")
	testutil.Eq(t, q.Get("db"), "telegraf")
	testutil.Eq(t, q.Get("epoch"), "s")
	testutil.Eq(t, q.Get("q"), `SELECT mean("usage") FROM "cpu" WHERE time > now() - 10m GROUP BY time(1m), "host"`)
}

func TestInstantSeveralFields(t *testing.T) {
	var req http.Request
	body := `{"results":[{"series":[{"name":"mem","columns":["time","used","free"],"values":[[1,10,90],[2,12,null]]}]}]}`
	srv := serve(t, 200, body, &req)
	s, err := newClient(t, config.SourceConfig{URL: srv.URL}).Instant(context.Background(), "select used, free from mem")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s, []source.Sample{
		{Labels: map[string]string{"field": "used"}, Value: fp(12)},
		{Labels: map[string]string{"field": "free"}, Value: fp(90)},
	})
	_, has := req.URL.Query()["db"]
	testutil.Require(t, !has, "db omitted when no database is set")
}

func TestRangeMacros(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, twoSeries, &req)
	c := newClient(t, config.SourceConfig{URL: srv.URL + "/prefix/", Database: "d"})
	start := time.Unix(1700000000, 0)
	ser, err := c.Range(context.Background(), `SELECT mean("usage") FROM "cpu" WHERE $timeFilter GROUP BY time($interval)`,
		start, start.Add(time.Hour), 30*time.Second)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, req.URL.Path, "/prefix/query")
	testutil.Eq(t, req.URL.Query().Get("q"),
		`SELECT mean("usage") FROM "cpu" WHERE time >= 1700000000s AND time <= 1700003600s GROUP BY time(30s)`)
	testutil.Eq(t, len(ser), 2)
	testutil.Eq(t, ser[0].Labels, map[string]string{"host": "a"})
	testutil.Eq(t, ser[0].Points, []source.Point{{T: 1700000000, V: fp(1.5)}, {T: 1700000010, V: fp(2.5)}, {T: 1700000020, V: nil}})
}

func TestOnlySelectOrShow(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, twoSeries, &req)
	c := newClient(t, config.SourceConfig{URL: srv.URL})
	for _, q := range []string{"DROP DATABASE x", "SELECT 1; DROP DATABASE x", "", "SELECT * INTO other FROM cpu", "DELETE FROM cpu"} {
		_, err := c.Instant(context.Background(), q)
		testutil.Require(t, err != nil, "rejected: "+q)
		_, err = c.Range(context.Background(), q, time.Unix(0, 0), time.Unix(60, 0), time.Second)
		testutil.Require(t, err != nil, "range rejected: "+q)
	}
	testutil.Require(t, req.URL == nil, "nothing was sent")
	for _, q := range []string{"SHOW DATABASES", "  show tag values with key = \"host\"", "SELECT x FROM m WHERE a = 'b;c'"} {
		testutil.Require(t, config.CheckInfluxQuery(q) == nil, "accepted: "+q)
	}
	err := config.CheckInfluxQuery("DROP DATABASE x")
	testutil.Eq(t, err.Error(), "query: only a single SELECT or SHOW statement is allowed")
}

func TestInfluxErrorField(t *testing.T) {
	var req http.Request
	srv := serve(t, 400, `{"error":"error parsing query: found DROP, expected SELECT at line 1, char 1 `+strings.Repeat("x", 200)+`"}`, &req)
	_, err := newClient(t, config.SourceConfig{URL: srv.URL}).Instant(context.Background(), "select 1")
	var se *source.Error
	testutil.Require(t, asErr(err, &se), err)
	testutil.Eq(t, se.Class, source.ClassServer)
	testutil.Require(t, strings.HasPrefix(se.Msg, "influxdb: error parsing query"), se.Msg)
	testutil.Require(t, len(se.Msg) <= len("influxdb: ")+120, len(se.Msg))

	// per-statement error inside results
	srv2 := serve(t, 200, `{"results":[{"statement_id":0,"error":"database not found: nope"}]}`, &req)
	_, err = newClient(t, config.SourceConfig{URL: srv2.URL}).Instant(context.Background(), "select 1")
	testutil.Require(t, asErr(err, &se) && se.Class == source.ClassServer && strings.Contains(se.Msg, "database not found"), err)
}

func TestEmptyResultIsNoValue(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, `{"results":[{"statement_id":0}]}`, &req)
	_, err := newClient(t, config.SourceConfig{URL: srv.URL}).Instant(context.Background(), "select 1")
	var se *source.Error
	testutil.Require(t, asErr(err, &se) && se.Class == source.ClassNoValue, err)
}

func TestStatusAndFormat(t *testing.T) {
	var req http.Request
	srv := serve(t, 401, `unauthorized`, &req)
	_, err := newClient(t, config.SourceConfig{URL: srv.URL}).Instant(context.Background(), "select 1")
	var se *source.Error
	testutil.Require(t, asErr(err, &se) && se.Class == source.ClassAuth, err)
	// I3: the status wins over a JSON error field, so the auth hint shows.
	srv = serve(t, 401, `{"error":"authorization failed"}`, &req)
	_, err = newClient(t, config.SourceConfig{URL: srv.URL}).Instant(context.Background(), "select 1")
	testutil.Require(t, asErr(err, &se) && se.Class == source.ClassAuth, err)
	srv = serve(t, 403, `{"error":"insufficient permissions"}`, &req)
	_, err = newClient(t, config.SourceConfig{URL: srv.URL}).Instant(context.Background(), "select 1")
	testutil.Require(t, asErr(err, &se) && se.Class == source.ClassForbidden, err)
	srv = serve(t, 200, `<html>`, &req)
	_, err = newClient(t, config.SourceConfig{URL: srv.URL}).Instant(context.Background(), "select 1")
	testutil.Require(t, asErr(err, &se) && se.Class == source.ClassFormat, err)
}

func TestTokenHeader(t *testing.T) {
	var req http.Request
	srv := serve(t, 200, twoSeries, &req)
	_, err := newClient(t, config.SourceConfig{URL: srv.URL, Token: "${EZDASH_SECRET_T}"}).Instant(context.Background(), "select 1")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, req.Header.Get("Authorization"), "Token tok-123")
}

func TestBasicAuthAndRedaction(t *testing.T) {
	var req http.Request
	srv := serve(t, 400, `{"error":"bad user carol / pw-456"}`, &req)
	c := newClient(t, config.SourceConfig{URL: srv.URL,
		BasicAuth: &config.BasicAuth{User: "${EZDASH_SECRET_U}", Password: "${EZDASH_SECRET_P}"}})
	_, err := c.Instant(context.Background(), "select 1")
	u, p, ok := req.BasicAuth()
	testutil.Require(t, ok && u == "carol" && p == "pw-456", u, p)
	testutil.Require(t, err != nil && !strings.Contains(err.Error(), "carol") && !strings.Contains(err.Error(), "pw-456"), err)

	_, err = New(config.SourceConfig{Name: "i", URL: srv.URL, Token: "${EZDASH_SECRET_T}",
		BasicAuth: &config.BasicAuth{User: "a"}}, resolver())
	testutil.Require(t, err != nil, "token and basic_auth together")
}

func asErr(err error, target **source.Error) bool {
	e, ok := err.(*source.Error)
	if ok {
		*target = e
	}
	return ok
}
