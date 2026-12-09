package probe

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/registry"
	"github.com/mschultheis/ezdash/internal/testutil"
)

const probePassword = "pr0be-passw0rd"

// probeEnv loads a config with one tile "f" of the fake template pointed
// at a FakeService and returns both plus the build function.
func probeEnv(t *testing.T) (*config.Config, *testutil.FakeService, func(config.SourceConfig) (source.Instant, error)) {
	t.Helper()
	svc := testutil.NewFakeService(t, probePassword)
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("widgets/fake.yaml", testutil.FakeTemplate)
	write("sources.yaml", "sources: {}\n")
	write("dashboard.yaml", "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
		"          - id: f\n            template: fake\n            params: { url: \""+svc.URL+"\", pw: \"${EZDASH_SECRET_PW}\" }\n")
	r := secrets.Resolver{Env: func(k string) (string, bool) {
		if k == "EZDASH_SECRET_PW" {
			return probePassword, true
		}
		return "", false
	}, Dir: t.TempDir()}
	c, err := config.LoadWith(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	return c, svc, func(sc config.SourceConfig) (source.Instant, error) { return registry.New(sc, r) }
}

// steps runs the probe and returns its steps without durations.
func steps(t *testing.T, c *config.Config, build func(config.SourceConfig) (source.Instant, error)) []source.TraceStep {
	t.Helper()
	tr, err := Tile(context.Background(), c, "f", build)
	testutil.Require(t, err == nil, err)
	out := tr.Snapshot()
	for i := range out {
		testutil.Require(t, out[i].DurationMs >= 0, "negative duration")
		out[i].DurationMs = 0
	}
	return out
}

func TestTileSteps(t *testing.T) {
	c, svc, build := probeEnv(t)
	got := steps(t, c, build)
	testutil.Eq(t, got, []source.TraceStep{
		{Kind: "login", Method: "POST", Path: "/api/auth", Status: 200, ContentType: "application/json", Result: "session found"},
		{Kind: "request", Method: "GET", Path: "/api/x", Status: 200, ContentType: "application/json"},
		{Kind: "value", Label: "V", Result: "42"},
	})
	testutil.Eq(t, svc.Logouts.Load(), int32(1)) // the probe's source was closed
}

func TestTileForbidden(t *testing.T) {
	c, fake, build := probeEnv(t)
	fake.Answer(403, "application/json", `{"error":"no"}`)
	got := steps(t, c, build)
	testutil.Eq(t, len(got), 3)
	testutil.Eq(t, got[1], source.TraceStep{Kind: "request", Method: "GET", Path: "/api/x", Status: 403,
		ContentType: "application/json", ErrorClass: "forbidden", Error: "HTTP 403: token lacks permission"})
	testutil.Eq(t, got[2], source.TraceStep{Kind: "value", Label: "V", ErrorClass: "forbidden", Error: "HTTP 403: token lacks permission"})
}

func TestTileBodyOnFormatAndNoValue(t *testing.T) {
	c, fake, build := probeEnv(t)
	fake.Answer(200, "text/html", "<html><body>login with "+probePassword+" and "+testutil.FakeSessionID+
		" "+strings.Repeat("x", 300)+"</body></html>")
	got := steps(t, c, build)
	testutil.Eq(t, got[1].ErrorClass, "format")
	body := got[1].Body
	testutil.Require(t, strings.HasPrefix(body, "<html><body>login with "), body)
	testutil.Require(t, !strings.Contains(body, probePassword) && !strings.Contains(body, testutil.FakeSessionID), body)
	testutil.Require(t, strings.Contains(body, strings.Repeat("x", 80)+"…") && !strings.Contains(body, strings.Repeat("x", 81)), body)
	testutil.Eq(t, got[2].ErrorClass, "format")
	testutil.Eq(t, got[2].Body, "")

	c, fake, build = probeEnv(t)
	fake.Answer(200, "application/json", `{"other": 1}`)
	got = steps(t, c, build)
	testutil.Eq(t, got[1].ErrorClass, "")
	testutil.Eq(t, got[1].Body, `{"other": 1}`)
	testutil.Eq(t, got[2].ErrorClass, "no_value")

	// A good answer carries no body.
	c, _, build = probeEnv(t)
	got = steps(t, c, build)
	testutil.Eq(t, got[1].Body, "")
}

func TestTileUnknown(t *testing.T) {
	c, _, build := probeEnv(t)
	_, err := Tile(context.Background(), c, "nope", build)
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "nope"), err)
}

func TestTileBuildError(t *testing.T) {
	c, _, _ := probeEnv(t)
	got := steps(t, c, func(config.SourceConfig) (source.Instant, error) {
		return nil, &source.Error{Class: "unreachable", Msg: "boom"}
	})
	testutil.Eq(t, got, []source.TraceStep{{Kind: "value", Label: "V", ErrorClass: "unreachable", Error: "boom"}})
}

// TestTileSecretInPaths: a secret in the source URL path and one in the
// login path's query show up nowhere in the steps, neither raw nor escaped.
// (A URL path cannot hold a raw "%": url.Parse refuses it.)
func TestTileSecretInPaths(t *testing.T) {
	const secret, pathSecret = "s3c w%dä/x", "s3d wä"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/api/auth"):
			_, _ = io.WriteString(w, `{"sid":"`+testutil.FakeSessionID+`"}`)
		case strings.HasSuffix(r.URL.Path, "/api/missing"):
			w.WriteHeader(404)
		default:
			_, _ = io.WriteString(w, `{"other": "`+secret+`"}`)
		}
	}))
	t.Cleanup(srv.Close)
	escaped := strings.NewReplacer("%", "%25", " ", "%20", "ä", "%C3%A4", "/", "%2F").Replace(secret)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sources.yaml"), []byte("sources:\n  s:\n    type: http\n"+
		"    url: \""+srv.URL+"/base/${EZDASH_SECRET_U}\"\n"+
		"    login: { path: \"/api/auth?pw=${EZDASH_SECRET_P}\", session: \"$.sid\", send_as: { header: X-SID } }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dashboard.yaml"), []byte("pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
		"          - id: f\n            title: F\n            widget: stat\n            values:\n"+
		"              - { label: A, source: s, query: \"/api/x $.v\" }\n"+
		"              - { label: B, source: s, query: \"/api/missing $.v\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := secrets.Resolver{Env: func(k string) (string, bool) {
		switch k {
		case "EZDASH_SECRET_P":
			return secret, true
		case "EZDASH_SECRET_U":
			return pathSecret, true
		}
		return "", false
	}, Dir: t.TempDir()}
	c, err := config.LoadWith(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	got := steps(t, c, func(sc config.SourceConfig) (source.Instant, error) { return registry.New(sc, r) })
	testutil.Eq(t, len(got), 5) // login, request, value A (no_value), request 404, value B
	testutil.Eq(t, got[3].Status, 404)
	testutil.Eq(t, got[2].ErrorClass, "no_value")
	all := fmt.Sprintf("%#v", got)
	testutil.Eq(t, got[1].Path, "/base/***/api/x")
	for _, v := range []string{secret, escaped, url.PathEscape(secret), url.QueryEscape(secret), "s3c",
		pathSecret, url.PathEscape(pathSecret), "s3d", "%C3%A4"} {
		testutil.Require(t, !strings.Contains(all, v), "leaked ", v, ": ", all)
	}
}
