package httpjson

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
)

func TestPromTextParse(t *testing.T) {
	in := `# HELP up Is it up.
# TYPE up gauge
up{job="a,b",msg="say \"hi\" \\ x\ny"} 1 1700000000000
up{job="c",} 0
plain 2.5
nan_metric NaN
inf_metric +Inf
`
	got, err := parsePromText([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"up": []any{
			map[string]any{"labels": map[string]any{"job": "a,b", "msg": "say \"hi\" \\ x\ny"}, "value": 1.0},
			map[string]any{"labels": map[string]any{"job": "c"}, "value": 0.0},
		},
		"plain":      []any{map[string]any{"labels": map[string]any{}, "value": 2.5}},
		"nan_metric": []any{map[string]any{"labels": map[string]any{}, "value": nil}},
		"inf_metric": []any{map[string]any{"labels": map[string]any{}, "value": nil}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func TestPromTextInvalid(t *testing.T) {
	for _, in := range []string{"{a=\"b\"} 1", "m{a=b} 1", "m{a=\"b} 1", "m abc", "m", "<html>"} {
		if _, err := parsePromText([]byte(in)); err == nil {
			t.Errorf("%q: expected error", in)
		}
	}
}

const kumaFixture = `# HELP monitor_status Monitor Status (1 = UP, 0= DOWN, 2= PENDING, 3= MAINTENANCE)
# TYPE monitor_status gauge
monitor_status{monitor_name="web",monitor_type="http",monitor_url="https://web.home.example/",monitor_hostname="null",monitor_port="null"} 1
monitor_status{monitor_name="db",monitor_type="port",monitor_url="https://",monitor_hostname="db.home.example",monitor_port="5432"} 1
monitor_status{monitor_name="dns",monitor_type="dns",monitor_url="https://",monitor_hostname="192.0.2.53",monitor_port="53"} 1
monitor_status{monitor_name="nas",monitor_type="ping",monitor_url="https://",monitor_hostname="192.0.2.10",monitor_port="null"} 0
`

func TestPromTextQuery(t *testing.T) {
	var accept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accept = r.Header.Get("Accept")
		_, _ = w.Write([]byte(kumaFixture))
	}))
	defer srv.Close()
	c, err := New(config.SourceConfig{Name: "kuma", URL: srv.URL, HTTP: config.HTTPOptions{Format: "prometheus"}}, resolver(nil))
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Query(context.Background(), "$.monitor_status[?(@.value == 1)] | count")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Samples) != 1 || res.Samples[0].Value == nil || *res.Samples[0].Value != 3 {
		t.Fatalf("got %+v", res)
	}
	if accept != "text/plain" {
		t.Errorf("Accept = %q", accept)
	}
}

func TestPromTextFormatError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>secret-page</html>"))
	}))
	defer srv.Close()
	c, err := New(config.SourceConfig{Name: "kuma", URL: srv.URL, HTTP: config.HTTPOptions{Format: "prometheus"}}, resolver(nil))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Query(context.Background(), "$.x")
	se, ok := err.(*source.Error)
	if !ok || se.Class != source.ClassFormat || strings.Contains(se.Msg, "secret-page") {
		t.Fatalf("got %#v", err)
	}
}
