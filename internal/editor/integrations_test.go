package editor

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

// fakeTile is a tile of the fake template pointed at svc, with the
// password as the reference EZDASH_SECRET_T (value "topsecret").
func fakeTile(svc *testutil.FakeService) map[string]any {
	return map[string]any{"tile": map[string]any{
		"id": "probe", "template": "fake",
		"params": map[string]any{"url": svc.URL, "pw": "${EZDASH_SECRET_T}"},
	}}
}

func newIntegrationsEnv(t *testing.T) (*apiEnv, *testutil.FakeService) {
	t.Helper()
	e := newAPIEnv(t)
	must(t, os.MkdirAll(filepath.Join(e.dir, "widgets"), 0o755))
	must(t, os.WriteFile(filepath.Join(e.dir, "widgets", "fake.yaml"), []byte(testutil.FakeTemplate), 0o644))
	return e, testutil.NewFakeService(t, "topsecret")
}

func TestIntegrationsList(t *testing.T) {
	e, _ := newIntegrationsEnv(t)
	must(t, os.WriteFile(filepath.Join(e.dir, "widgets", "broken.yaml"), []byte("ezdash_template: 1\nbogus: `x`\n"), 0o644))
	code, out := e.do("GET", "/api/editor/integrations", nil)
	testutil.Eq(t, code, 200)
	byName := map[string]map[string]any{}
	for _, it := range out["integrations"].([]any) {
		m := it.(map[string]any)
		byName[m["name"].(string)] = m
	}
	argo := byName["argocd"]
	testutil.Require(t, argo != nil, "argocd missing")
	testutil.Eq(t, argo["origin"], "builtin")
	params := map[string]map[string]any{}
	for _, p := range argo["params"].([]any) {
		m := p.(map[string]any)
		params[m["name"].(string)] = m
	}
	testutil.Eq(t, params["url"]["required"], true)
	testutil.Eq(t, params["token"]["secret"], true)
	testutil.Eq(t, params["title"]["default"], "Argo CD")
	testutil.Eq(t, byName["fake"]["origin"], "user")
	errs := out["errors"].([]any)
	testutil.Eq(t, len(errs), 1)
	testutil.Require(t, strings.HasPrefix(errs[0].(string), "widgets/broken.yaml:"), errs[0])
}

func TestTestEndpointSteps(t *testing.T) {
	e, svc := newIntegrationsEnv(t)
	before := e.file("dashboard.yaml")
	code, out := e.do("POST", "/api/editor/test", fakeTile(svc))
	testutil.Eq(t, code, 200)
	steps := out["steps"].([]any)
	var kinds []string
	for _, s := range steps {
		kinds = append(kinds, s.(map[string]any)["kind"].(string))
	}
	testutil.Eq(t, kinds, []string{"login", "request", "value"})
	login := steps[0].(map[string]any)
	testutil.Eq(t, login["path"], "/api/auth")
	testutil.Eq(t, login["status"], 200.0)
	testutil.Eq(t, login["result"], "session found")
	req := steps[1].(map[string]any)
	testutil.Eq(t, req["method"], "GET")
	testutil.Eq(t, req["path"], "/api/x")
	testutil.Eq(t, req["content_type"], "application/json")
	testutil.Eq(t, steps[2].(map[string]any)["result"], "42")
	testutil.Eq(t, e.file("dashboard.yaml"), before) // nothing written
	testutil.Eq(t, svc.Logouts.Load(), int32(1))
	// One info line per run: template and host, never the secret or the port's path.
	logged := e.log.String()
	testutil.Require(t, strings.Count(logged, "editor: test connection") == 1, logged)
	testutil.Require(t, strings.Contains(logged, "template=fake") && strings.Contains(logged, "hosts=[127.0.0.1]") &&
		strings.Contains(logged, "failed=0"), logged)
	testutil.Require(t, !strings.Contains(logged, "topsecret") && !strings.Contains(logged, "/api/"), logged)

	// An invalid tile: 400 with the loader error.
	code, out = e.do("POST", "/api/editor/test", map[string]any{"tile": map[string]any{"template": "fake", "params": map[string]any{"url": svc.URL}}})
	testutil.Eq(t, code, 400)
	testutil.Require(t, strings.Contains(out["error"].(string), "pw"), out)
	code, _ = e.do("POST", "/api/editor/test", map[string]any{"tile": map[string]any{"widget": "nope", "title": "x"}})
	testutil.Eq(t, code, 400)
	code, _ = e.do("POST", "/api/editor/test", map[string]any{})
	testutil.Eq(t, code, 400)
}

func TestTestEndpointReturnsTemplateHints(t *testing.T) {
	e, svc := newIntegrationsEnv(t)
	must(t, os.WriteFile(filepath.Join(e.dir, "widgets", "fakehints.yaml"),
		[]byte(testutil.FakeTemplate+"meta:\n  hints:\n    auth: use the key\n"), 0o644))
	tile := fakeTile(svc)
	tile["tile"].(map[string]any)["template"] = "fakehints"
	code, out := e.do("POST", "/api/editor/test", tile)
	testutil.Eq(t, code, 200)
	testutil.Eq(t, out["hints"], map[string]any{"auth": "use the key"})
	code, out = e.do("POST", "/api/editor/test", fakeTile(svc))
	testutil.Eq(t, code, 200)
	_, has := out["hints"]
	testutil.Require(t, !has, out)
}

func TestTestEndpointRedactsBody(t *testing.T) {
	e, svc := newIntegrationsEnv(t)
	svc.Answer(200, "text/html; charset=utf-8", "<!doctype html><html><p>token topsecret</p><p>session "+testutil.FakeSessionID+"</p></html>")
	code, out := e.do("POST", "/api/editor/test", fakeTile(svc)) // e.do fails on "topsecret" anywhere
	testutil.Eq(t, code, 200)
	req := out["steps"].([]any)[1].(map[string]any)
	testutil.Eq(t, req["error_class"], "format")
	body := req["body"].(string)
	testutil.Require(t, strings.HasPrefix(body, "<!doctype html>"), body)
	testutil.Require(t, !strings.Contains(body, testutil.FakeSessionID), body)
}

func TestTestEndpointRateLimited(t *testing.T) {
	e, _ := newIntegrationsEnv(t)
	bad := map[string]any{"tile": map[string]any{"widget": "nope", "title": "x"}}
	for i := range testRateLimit {
		code, _ := e.do("POST", "/api/editor/test", bad)
		testutil.Require(t, code == 400, "request ", i, ": ", code)
	}
	r := httptest.NewRequest("POST", "/api/editor/test", strings.NewReader(`{"tile":{"widget":"nope"}}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	testutil.Eq(t, w.Code, 429)
	// fakeClock ticks 1 s per call: the first test was 10 s ago.
	testutil.Eq(t, w.Header().Get("Retry-After"), "50")
	testutil.Require(t, strings.Contains(w.Body.String(), "too many tests"), w.Body.String())
}
