package editor

import (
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

	// An invalid tile: 400 with the loader error.
	code, out = e.do("POST", "/api/editor/test", map[string]any{"tile": map[string]any{"template": "fake", "params": map[string]any{"url": svc.URL}}})
	testutil.Eq(t, code, 400)
	testutil.Require(t, strings.Contains(out["error"].(string), "pw"), out)
	code, _ = e.do("POST", "/api/editor/test", map[string]any{"tile": map[string]any{"widget": "nope", "title": "x"}})
	testutil.Eq(t, code, 400)
	code, _ = e.do("POST", "/api/editor/test", map[string]any{})
	testutil.Eq(t, code, 400)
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
	code, out := e.do("POST", "/api/editor/test", bad)
	testutil.Eq(t, code, 429)
	testutil.Require(t, out["error"] != nil, out)
}
