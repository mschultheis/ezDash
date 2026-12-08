package zabbix

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

type rangeFake struct {
	mu      sync.Mutex
	items   string
	history map[int]string // history value_type -> result JSON
	trends  string
	calls   []rpcReq
	srv     *httptest.Server
}

func newRangeFake(t *testing.T, items string) *rangeFake {
	f := &rangeFake{items: items, history: map[int]string{}, trends: `[]`}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req rpcReq
		testutil.Require(t, json.Unmarshal(b, &req) == nil, "bad body")
		f.mu.Lock()
		f.calls = append(f.calls, req)
		f.mu.Unlock()
		res := `[]`
		switch req.Method {
		case "apiinfo.version":
			res = `"7.0.6"`
		case "item.get":
			res = f.items
		case "history.get":
			var p struct {
				History int `json:"history"`
			}
			json.Unmarshal(req.Params, &p)
			if s, ok := f.history[p.History]; ok {
				res = s
			}
		case "trend.get":
			res = f.trends
		}
		io.WriteString(w, `{"jsonrpc":"2.0","result":`+res+`,"id":`+itoa(req.ID)+`}`)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *rangeFake) client(t *testing.T) *Client {
	t.Helper()
	c, err := New(config.SourceConfig{Name: "z", Type: "zabbix", URL: f.srv.URL + "/api_jsonrpc.php", Token: "${EZDASH_SECRET_T}"}, resolver())
	testutil.Require(t, err == nil, err)
	return c
}

func (f *rangeFake) byMethod(m string) []rpcReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []rpcReq
	for _, r := range f.calls {
		if r.Method == m {
			out = append(out, r)
		}
	}
	return out
}

func fp(v float64) *float64 { return &v }

func TestRangeHistoryBucketed(t *testing.T) {
	f := newRangeFake(t, `[
	 {"itemid":"1","name":"A","key_":"a.k","value_type":"0"},
	 {"itemid":"2","name":"B","key_":"b.k","value_type":"3"}]`)
	f.history[0] = `[{"itemid":"1","clock":"1000","value":"1","ns":"0"},{"itemid":"1","clock":"1030","value":"3","ns":"0"},
	 {"itemid":"1","clock":"1061","value":"5","ns":"0"},{"itemid":"1","clock":"1090","value":"7","ns":"0"}]`
	f.history[3] = `[{"itemid":"2","clock":"1005","value":"10","ns":"0"},{"itemid":"2","clock":"1065","value":"20","ns":"0"}]`
	start, end := time.Unix(900, 0), time.Unix(1200, 0)
	got, err := f.client(t).Range(context.Background(), "h:*.k", start, end, time.Minute)
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(got) == 2, got)
	testutil.Eq(t, got[0].Labels, map[string]string{"key": "a.k", "name": "A"})
	testutil.Eq(t, got[0].Points, []source.Point{{T: 960, V: fp(1)}, {T: 1020, V: fp(4)}, {T: 1080, V: fp(7)}})
	testutil.Eq(t, got[1].Labels["key"], "b.k")
	testutil.Eq(t, got[1].Points, []source.Point{{T: 960, V: fp(10)}, {T: 1020, V: fp(20)}})

	hist := f.byMethod("history.get")
	testutil.Eq(t, len(hist), 2)
	var p struct {
		History   int      `json:"history"`
		ItemIDs   []string `json:"itemids"`
		TimeFrom  int64    `json:"time_from"`
		TimeTill  int64    `json:"time_till"`
		SortField string   `json:"sortfield"`
		SortOrder string   `json:"sortorder"`
		Output    string   `json:"output"`
	}
	testutil.Require(t, json.Unmarshal(hist[0].Params, &p) == nil, "params")
	testutil.Eq(t, p.History, 0)
	testutil.Eq(t, p.ItemIDs, []string{"1"})
	testutil.Eq(t, p.TimeFrom, int64(900))
	testutil.Eq(t, p.TimeTill, int64(1200))
	testutil.Eq(t, p.SortField, "clock")
	testutil.Eq(t, p.SortOrder, "ASC")
	testutil.Eq(t, p.Output, "extend")
	testutil.Require(t, json.Unmarshal(hist[1].Params, &p) == nil, "params")
	testutil.Eq(t, p.History, 3)
	testutil.Eq(t, p.ItemIDs, []string{"2"})
	testutil.Eq(t, len(f.byMethod("trend.get")), 0)
}

func TestRangeUsesTrendsBeyond48h(t *testing.T) {
	f := newRangeFake(t, `[{"itemid":"1","name":"A","key_":"a.k","value_type":"0"}]`)
	f.trends = `[{"itemid":"1","clock":"7200","value_avg":"2"},{"itemid":"1","clock":"10800","value_avg":"4"},{"itemid":"1","clock":"14400","value_avg":"bad"}]`
	end := time.Unix(1_000_000, 0)
	got, err := f.client(t).Range(context.Background(), "h:a.k", end.Add(-7*24*time.Hour), end, 2*time.Hour)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(f.byMethod("history.get")), 0)
	tr := f.byMethod("trend.get")
	testutil.Require(t, len(tr) == 1, "one trend.get")
	var p struct {
		Output  []string `json:"output"`
		ItemIDs []string `json:"itemids"`
	}
	testutil.Require(t, json.Unmarshal(tr[0].Params, &p) == nil, "params")
	testutil.Eq(t, p.Output, []string{"itemid", "clock", "value_avg"})
	testutil.Eq(t, p.ItemIDs, []string{"1"})
	// 7200 and 10800 -> buckets 7200 (2h grid) and 7200: mean 3; 14400 skipped
	testutil.Eq(t, got[0].Points, []source.Point{{T: 7200, V: fp(3)}})
}

func TestRangeNotNumeric(t *testing.T) {
	f := newRangeFake(t, `[{"itemid":"1","name":"v","key_":"agent.version","value_type":"4"}]`)
	_, err := f.client(t).Range(context.Background(), "nas01:agent.version", time.Unix(0, 0), time.Unix(60, 0), time.Minute)
	testutil.Require(t, err != nil, "expected error")
	testutil.Eq(t, err.Error(), `item "agent.version" on "nas01" is not numeric`)
}

func TestRangeWildcardSkipsNonNumeric(t *testing.T) {
	f := newRangeFake(t, `[
	 {"itemid":"1","name":"A","key_":"a.k","value_type":"0"},
	 {"itemid":"2","name":"V","key_":"v.k","value_type":"4"}]`)
	f.history[0] = `[{"itemid":"1","clock":"1000","value":"1","ns":"0"}]`
	got, err := f.client(t).Range(context.Background(), "h:*.k", time.Unix(900, 0), time.Unix(1200, 0), time.Minute)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(got), 1)
	testutil.Eq(t, got[0].Labels["key"], "a.k")
}

func TestRangeEmpty(t *testing.T) {
	f := newRangeFake(t, `[]`)
	got, err := f.client(t).Range(context.Background(), "h:k", time.Unix(0, 0), time.Unix(60, 0), time.Minute)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, got, []source.Series{})
	testutil.Eq(t, len(f.byMethod("history.get")), 0)
}

func TestBucketSkipsInvalid(t *testing.T) {
	nan := rawPoint{Clock: "1000", Value: "NaN"}
	inf := rawPoint{Clock: "1001", Value: "+Inf"}
	badClock := rawPoint{Clock: "x", Value: "1"}
	got := bucket([]rawPoint{nan, inf, badClock, {Clock: "1200", Value: "2"}}, time.Minute)
	testutil.Eq(t, got, []source.Point{{T: 1200, V: fp(2)}})
	testutil.Eq(t, len(bucket(nil, time.Minute)), 0)
}

// A 3-minute item at a 90 s step: buckets widen to 270 s (>= 1.2 x 180 s), so
// none stays empty and two items with offset polling share one grid.
func TestBucketWidensForSparseItems(t *testing.T) {
	var a, b []rawPoint
	for i := int64(0); i < 10; i++ {
		a = append(a, rawPoint{Clock: strconv.FormatInt(1800+i*180, 10), Value: "1"})
		b = append(b, rawPoint{Clock: strconv.FormatInt(1890+i*180+3, 10), Value: "2"})
	}
	ga, gb := bucket(a, 90*time.Second), bucket(b, 90*time.Second)
	for _, g := range [][]source.Point{ga, gb} {
		for i := 1; i < len(g); i++ {
			testutil.Eq(t, g[i].T-g[i-1].T, int64(270))
		}
	}
	testutil.Eq(t, ga[0].T%270, int64(0))
	testutil.Eq(t, gb[0].T%270, int64(0))
	testutil.Eq(t, effectiveStep(a, 90), int64(270))
	testutil.Eq(t, effectiveStep(a, 300), int64(300))   // dense enough: unchanged
	testutil.Eq(t, effectiveStep(a[:2], 90), int64(90)) // too few samples
}
