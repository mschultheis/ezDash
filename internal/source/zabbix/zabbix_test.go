package zabbix

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func resolver() secrets.Resolver {
	env := map[string]string{"EZDASH_SECRET_T": "t1"}
	return secrets.Resolver{Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, Dir: "/nonexistent"}
}

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	ID      int             `json:"id"`
	Auth    *string         `json:"auth"`
	// raw request details
	authHeader  string
	contentType string
	path        string
	httpMethod  string
}

// fake is a Zabbix API stand-in recording every request.
type fake struct {
	mu      sync.Mutex
	version string
	items   string // JSON for item.get result
	itemErr string // if set, raw JSON "error" object for item.get
	reqs    []rpcReq
	srv     *httptest.Server
}

func newFake(t *testing.T, version, items string) *fake {
	f := &fake{version: version, items: items}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req rpcReq
		if err := json.Unmarshal(b, &req); err != nil {
			t.Errorf("bad body %s: %v", b, err)
		}
		req.authHeader = r.Header.Get("Authorization")
		req.contentType = r.Header.Get("Content-Type")
		req.path = r.URL.Path
		req.httpMethod = r.Method
		f.mu.Lock()
		f.reqs = append(f.reqs, req)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "apiinfo.version":
			io.WriteString(w, `{"jsonrpc":"2.0","result":"`+f.version+`","id":`+itoa(req.ID)+`}`)
		case "item.get":
			if f.itemErr != "" {
				io.WriteString(w, `{"jsonrpc":"2.0","error":`+f.itemErr+`,"id":`+itoa(req.ID)+`}`)
				return
			}
			io.WriteString(w, `{"jsonrpc":"2.0","result":`+f.items+`,"id":`+itoa(req.ID)+`}`)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

func (f *fake) client(t *testing.T) *Client {
	t.Helper()
	c, err := New(config.SourceConfig{Name: "z", Type: "zabbix", URL: f.srv.URL + "/api_jsonrpc.php", Token: "${EZDASH_SECRET_T}"}, resolver())
	testutil.Require(t, err == nil, err)
	return c
}

func (f *fake) count(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.reqs {
		if r.Method == method {
			n++
		}
	}
	return n
}

func (f *fake) last(method string) rpcReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.reqs) - 1; i >= 0; i-- {
		if f.reqs[i].Method == method {
			return f.reqs[i]
		}
	}
	return rpcReq{}
}

const oneItem = `[{"itemid":"100","name":"CPU util","key_":"system.cpu.util","value_type":"0","units":"%","lastvalue":"12.5","lastclock":"1700000000"}]`

func TestInstantBearer(t *testing.T) {
	f := newFake(t, "7.0.6", oneItem)
	c := f.client(t)
	got, err := c.Instant(context.Background(), "nas01:system.cpu.util")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(got), 1)
	testutil.Require(t, got[0].Value != nil && *got[0].Value == 12.5, "value")
	testutil.Eq(t, got[0].Labels, map[string]string{"key": "system.cpu.util", "name": "CPU util"})

	v := f.last("apiinfo.version")
	testutil.Eq(t, v.authHeader, "")
	testutil.Require(t, v.Auth == nil, "version call must not carry auth")
	testutil.Eq(t, v.httpMethod, "POST")
	testutil.Eq(t, v.contentType, "application/json-rpc")
	testutil.Eq(t, v.JSONRPC, "2.0")

	r := f.last("item.get")
	testutil.Eq(t, r.authHeader, "Bearer t1")
	testutil.Require(t, r.Auth == nil, "bearer mode must not put auth in body")
	testutil.Eq(t, r.contentType, "application/json-rpc")
	testutil.Eq(t, r.path, "/api_jsonrpc.php")
	var p map[string]any
	testutil.Require(t, json.Unmarshal(r.Params, &p) == nil, "params")
	testutil.Eq(t, p["host"], "nas01")
	testutil.Eq(t, p["filter"], map[string]any{"key_": "system.cpu.util"})
	testutil.Eq(t, p["output"], []any{"itemid", "name", "key_", "value_type", "units", "lastvalue", "lastclock"})
	_, hasSearch := p["search"]
	testutil.Require(t, !hasSearch, "exact query must not use search")
	testutil.Require(t, v.ID < r.ID, "ids must ascend")
}

func TestWildcardSearch(t *testing.T) {
	f := newFake(t, "7.0.6", `[
 {"itemid":"2","name":"b","key_":"net.if.in[eth1]","value_type":"3","units":"bps","lastvalue":"5","lastclock":"1"},
 {"itemid":"1","name":"a","key_":"net.if.in[eth0]","value_type":"3","units":"bps","lastvalue":"7","lastclock":"1"}]`)
	c := f.client(t)
	got, err := c.Instant(context.Background(), "h:net.if.in[*]")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(got), 2)
	testutil.Eq(t, got[0].Labels["key"], "net.if.in[eth0]")
	testutil.Eq(t, got[1].Labels["key"], "net.if.in[eth1]")
	var p map[string]any
	testutil.Require(t, json.Unmarshal(f.last("item.get").Params, &p) == nil, "params")
	testutil.Eq(t, p["search"], map[string]any{"key_": "net.if.in[*]"})
	testutil.Eq(t, p["searchWildcardsEnabled"], true)
	_, hasFilter := p["filter"]
	testutil.Require(t, !hasFilter, "wildcard query must not use filter")
}

func TestInstantLegacyAuthField(t *testing.T) {
	f := newFake(t, "6.0.30", oneItem)
	c := f.client(t)
	_, err := c.Instant(context.Background(), "nas01:system.cpu.util")
	testutil.Require(t, err == nil, err)
	r := f.last("item.get")
	testutil.Require(t, r.Auth != nil && *r.Auth == "t1", "auth field")
	testutil.Eq(t, r.authHeader, "")
	testutil.Require(t, f.last("apiinfo.version").Auth == nil, "version call without auth")
}

func TestVersionBoundary(t *testing.T) {
	for v, bearer := range map[string]bool{"6.4.0": true, "6.4": true, "6.2.9": false, "10.0.1": true, "7.0.0alpha1": true} {
		f := newFake(t, v, oneItem)
		c := f.client(t)
		_, err := c.Instant(context.Background(), "h:system.cpu.util")
		testutil.Require(t, err == nil, v, err)
		testutil.Eq(t, f.last("item.get").authHeader == "Bearer t1", bearer)
	}
}

func TestVersionCached(t *testing.T) {
	f := newFake(t, "7.0.6", oneItem)
	c := f.client(t)
	for i := 0; i < 2; i++ {
		_, err := c.Instant(context.Background(), "nas01:system.cpu.util")
		testutil.Require(t, err == nil, err)
	}
	testutil.Eq(t, f.count("apiinfo.version"), 1)
	testutil.Eq(t, f.count("item.get"), 2)
}

func TestNoDataYet(t *testing.T) {
	f := newFake(t, "7.0.6", `[{"itemid":"1","name":"n","key_":"k","value_type":"0","units":"","lastvalue":"","lastclock":"0"}]`)
	got, err := f.client(t).Instant(context.Background(), "h:k")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(got), 1)
	testutil.Require(t, got[0].Value == nil, "nil value")
}

func TestNaNValue(t *testing.T) {
	f := newFake(t, "7.0.6", `[{"itemid":"1","name":"n","key_":"k","value_type":"0","units":"","lastvalue":"NaN","lastclock":"5"}]`)
	got, err := f.client(t).Instant(context.Background(), "h:k")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, got[0].Value == nil, "nil value")
}

func TestNotNumeric(t *testing.T) {
	f := newFake(t, "7.0.6", `[{"itemid":"1","name":"Agent version","key_":"agent.version","value_type":"1","units":"","lastvalue":"7.0.1","lastclock":"5"}]`)
	_, err := f.client(t).Instant(context.Background(), "nas01:agent.version")
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, err.Error(), `item "agent.version" on "nas01" is not numeric`)
}

func TestWildcardSkipsNonNumeric(t *testing.T) {
	f := newFake(t, "7.0.6", `[
 {"itemid":"1","name":"a","key_":"agent.hostname","value_type":"1","units":"","lastvalue":"nas","lastclock":"1"},
 {"itemid":"2","name":"b","key_":"agent.ping","value_type":"3","units":"","lastvalue":"1","lastclock":"1"}]`)
	got, err := f.client(t).Instant(context.Background(), "h:agent.*")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(got), 1)
	testutil.Eq(t, got[0].Labels["key"], "agent.ping")
}

func TestNoItems(t *testing.T) {
	f := newFake(t, "7.0.6", `[]`)
	got, err := f.client(t).Instant(context.Background(), "h:k")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(got), 0)
}

func TestRPCErrorRedacted(t *testing.T) {
	f := newFake(t, "7.0.6", `[]`)
	f.itemErr = `{"code":-32602,"message":"Invalid params.","data":"Not authorized. token t1"}`
	_, err := f.client(t).Instant(context.Background(), "h:k")
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, err.Error(), "zabbix: Invalid params. Not authorized. token ***")
}

func TestHTTPStatusWithoutRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(502)
		io.WriteString(w, "<html>bad gateway</html>")
	}))
	defer srv.Close()
	c, err := New(config.SourceConfig{Name: "z", URL: srv.URL, Token: "${EZDASH_SECRET_T}"}, resolver())
	testutil.Require(t, err == nil, err)
	_, err = c.Instant(context.Background(), "h:k")
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, err.Error(), "zabbix: HTTP 502")
}

func TestInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "not json")
	}))
	defer srv.Close()
	c, err := New(config.SourceConfig{Name: "z", URL: srv.URL, Token: "${EZDASH_SECRET_T}"}, resolver())
	testutil.Require(t, err == nil, err)
	_, err = c.Instant(context.Background(), "h:k")
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, err.Error(), "zabbix: invalid JSON response")
}

func TestVersionRetriedAfterFailure(t *testing.T) {
	var n int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req rpcReq
		json.Unmarshal(b, &req)
		mu.Lock()
		n++
		first := n == 1
		mu.Unlock()
		if req.Method == "apiinfo.version" && first {
			w.WriteHeader(503)
			return
		}
		if req.Method == "apiinfo.version" {
			io.WriteString(w, `{"jsonrpc":"2.0","result":"7.0.0","id":1}`)
			return
		}
		io.WriteString(w, `{"jsonrpc":"2.0","result":[],"id":2}`)
	}))
	defer srv.Close()
	c, err := New(config.SourceConfig{Name: "z", URL: srv.URL, Token: "${EZDASH_SECRET_T}"}, resolver())
	testutil.Require(t, err == nil, err)
	_, err = c.Instant(context.Background(), "h:k")
	testutil.Require(t, err != nil, "first call should fail")
	_, err = c.Instant(context.Background(), "h:k")
	testutil.Require(t, err == nil, err)
}

func TestURLPathAppended(t *testing.T) {
	f := newFake(t, "7.0.6", `[]`)
	for _, base := range []string{f.srv.URL, f.srv.URL + "/", f.srv.URL + "/zabbix"} {
		c, err := New(config.SourceConfig{Name: "z", URL: base, Token: "${EZDASH_SECRET_T}"}, resolver())
		testutil.Require(t, err == nil, err)
		_, err = c.Instant(context.Background(), "h:k")
		testutil.Require(t, err == nil, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	paths := map[string]bool{}
	for _, r := range f.reqs {
		paths[r.path] = true
	}
	testutil.Eq(t, paths, map[string]bool{"/api_jsonrpc.php": true, "/zabbix/api_jsonrpc.php": true})

	// a path already ending in .php is kept
	c, err := New(config.SourceConfig{Name: "z", URL: f.srv.URL + "/x/api_jsonrpc.php", Token: "${EZDASH_SECRET_T}"}, resolver())
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.endpoint.Path, "/x/api_jsonrpc.php")
}

func TestTokenRequired(t *testing.T) {
	_, err := New(config.SourceConfig{Name: "z", URL: "http://example.invalid"}, resolver())
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, err.Error(), `source "z": zabbix requires token`)
}

func TestInstantBadQuery(t *testing.T) {
	f := newFake(t, "7.0.6", `[]`)
	_, err := f.client(t).Instant(context.Background(), "nohost")
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, f.count("apiinfo.version"), 0)
}
