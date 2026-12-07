package editor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

const apiDashboard = `# Main dashboard – hand written
pages:
  - name: P
    groups:
      - name: G
        tiles:
          # the link tile
          - id: lnk
            title: L # inline comment
            widget: link
            href: http://x

          - id: other
            title: O
            widget: link
            href: http://y
`

const apiSources = `# sources
sources:
  vm:
    type: prometheus
    url: http://vm:8428
    headers:
      Authorization: "Bearer ${EZDASH_SECRET_T}"
  Legacy.Name:
    type: prometheus
    url: http://legacy:8428
`

// apiEnv is an editor handler over a temp config dir. Every response body
// is checked for the secret value.
type apiEnv struct {
	t   *testing.T
	dir string
	h   http.Handler
}

func newAPIEnv(t *testing.T) *apiEnv {
	t.Helper()
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "ezdash.yaml"), []byte("title: Home\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "sources.yaml"), []byte(apiSources), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "dashboard.yaml"), []byte(apiDashboard), 0o644))
	r := secrets.Resolver{Env: func(k string) (string, bool) {
		if k == "EZDASH_SECRET_T" {
			return "topsecret", true
		}
		return "", false
	}, Dir: t.TempDir()}
	st := NewStore(dir, r, fakeClock(time.Second))
	return &apiEnv{t: t, dir: dir, h: NewHandler(st, func(h http.Handler) http.Handler { return h })}
}

func (e *apiEnv) do(method, target string, body any) (int, map[string]any) {
	e.t.Helper()
	var rd *strings.Reader
	switch b := body.(type) {
	case nil:
		rd = strings.NewReader("")
	case string:
		rd = strings.NewReader(b)
	default:
		j, err := json.Marshal(b)
		must(e.t, err)
		rd = strings.NewReader(string(j))
	}
	r := httptest.NewRequest(method, target, rd)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	raw := w.Body.String()
	testutil.Require(e.t, !strings.Contains(raw, "topsecret"), method, " ", target, " leaked the secret: ", raw)
	testutil.Eq(e.t, w.Header().Get("Cache-Control"), "no-store")
	var out map[string]any
	if raw != "" {
		testutil.Require(e.t, json.Unmarshal([]byte(raw), &out) == nil, "not JSON: ", raw)
	}
	return w.Code, out
}

func (e *apiEnv) file(name string) string {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.dir, name))
	must(e.t, err)
	return string(b)
}

func (e *apiEnv) version(name string) string {
	e.t.Helper()
	code, out := e.do("GET", "/api/editor/files/"+name, nil)
	testutil.Eq(e.t, code, 200)
	return out["version"].(string)
}

func TestTileRoundtrip(t *testing.T) {
	e := newAPIEnv(t)
	code, out := e.do("GET", "/api/editor/tiles/lnk", nil)
	testutil.Eq(t, code, 200)
	v0 := out["version"].(string)
	testutil.Eq(t, v0, Version([]byte(apiDashboard)))
	pos := out["pos"].(map[string]any)
	testutil.Eq(t, pos["page"], 0.0)
	testutil.Eq(t, pos["group"], 0.0)
	testutil.Eq(t, pos["index"], 0.0)
	tile := out["tile"].(map[string]any)
	testutil.Eq(t, tile["title"], "L")

	tile["title"] = "Neu"
	code, out = e.do("PUT", "/api/editor/tiles/lnk", map[string]any{"tile": tile, "version": v0})
	testutil.Eq(t, code, 200)
	v1 := out["version"].(string)
	f := e.file("dashboard.yaml")
	testutil.Eq(t, v1, Version([]byte(f)))
	testutil.Require(t, strings.Contains(f, "title: Neu # inline comment"), f)
	testutil.Require(t, strings.Contains(f, "# Main dashboard – hand written\n"), f)
	testutil.Require(t, strings.Contains(f, "# the link tile\n"), f)

	// Second PUT with the old version: 409 with the current content.
	tile["title"] = "Stale"
	code, out = e.do("PUT", "/api/editor/tiles/lnk", map[string]any{"tile": tile, "version": v0})
	testutil.Eq(t, code, 409)
	testutil.Eq(t, out["error"], "conflict")
	testutil.Eq(t, out["content"], f)
	testutil.Eq(t, out["version"], v1)
	testutil.Eq(t, e.file("dashboard.yaml"), f)
}

func TestTileOps(t *testing.T) {
	e := newAPIEnv(t)
	v := e.version("dashboard.yaml")

	// Insert at the end of the group.
	code, out := e.do("POST", "/api/editor/tiles", map[string]any{
		"pos":     map[string]any{"page": 0, "group": 0, "index": -1},
		"tile":    map[string]any{"id": "new", "title": "N", "widget": "link", "href": "http://n"},
		"version": v,
	})
	testutil.Eq(t, code, 201)
	v = out["version"].(string)
	code, out = e.do("GET", "/api/editor/tiles/new", nil)
	testutil.Eq(t, code, 200)
	testutil.Eq(t, out["pos"].(map[string]any)["index"], 2.0)

	// Move it to the front.
	code, out = e.do("POST", "/api/editor/tiles/new/move", map[string]any{
		"pos": map[string]any{"page": 0, "group": 0, "index": 0}, "version": v})
	testutil.Eq(t, code, 200)
	v = out["version"].(string)
	_, out = e.do("GET", "/api/editor/tiles/new", nil)
	testutil.Eq(t, out["pos"].(map[string]any)["index"], 0.0)

	// Bad positions are 400 and write nothing.
	before := e.file("dashboard.yaml")
	code, _ = e.do("POST", "/api/editor/tiles/new/move", map[string]any{
		"pos": map[string]any{"page": 0, "group": 5, "index": 0}, "version": v})
	testutil.Eq(t, code, 400)
	code, _ = e.do("POST", "/api/editor/tiles", map[string]any{
		"pos": map[string]any{"page": 3, "group": 0, "index": 0}, "tile": map[string]any{"title": "x"}, "version": v})
	testutil.Eq(t, code, 400)
	testutil.Eq(t, e.file("dashboard.yaml"), before)

	// Invalid tile (unknown widget) is 422.
	code, out = e.do("PUT", "/api/editor/tiles/new", map[string]any{
		"tile": map[string]any{"id": "new", "title": "N", "widget": "gauge"}, "version": v})
	testutil.Eq(t, code, 422)
	testutil.Require(t, out["error"] != "", "error message")
	testutil.Eq(t, e.file("dashboard.yaml"), before)

	// Delete needs the version as query parameter.
	code, _ = e.do("DELETE", "/api/editor/tiles/new", nil)
	testutil.Eq(t, code, 400)
	code, out = e.do("DELETE", "/api/editor/tiles/new?version="+v, nil)
	testutil.Eq(t, code, 200)
	testutil.Eq(t, out["version"], Version([]byte(e.file("dashboard.yaml"))))
	code, _ = e.do("GET", "/api/editor/tiles/new", nil)
	testutil.Eq(t, code, 404)

	// Unknown tile, unknown fields, broken JSON.
	v = e.version("dashboard.yaml")
	code, _ = e.do("PUT", "/api/editor/tiles/nope", map[string]any{"tile": map[string]any{"title": "x"}, "version": v})
	testutil.Eq(t, code, 404)
	code, _ = e.do("PUT", "/api/editor/tiles/lnk", map[string]any{"tile": map[string]any{"title": "x"}, "version": v, "extra": 1})
	testutil.Eq(t, code, 400)
	code, _ = e.do("PUT", "/api/editor/tiles/lnk", `{"tile":`)
	testutil.Eq(t, code, 400)
	code, _ = e.do("PUT", "/api/editor/tiles/lnk", `{"tile":{"title":"x"}}`)
	testutil.Eq(t, code, 409) // missing version never matches
}

func TestAPITileAnchorsRefused(t *testing.T) {
	e := newAPIEnv(t)
	doc := "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n          - &a {id: a, title: A, widget: link, href: \"http://a\"}\n"
	must(t, os.WriteFile(filepath.Join(e.dir, "dashboard.yaml"), []byte(doc), 0o644))
	code, out := e.do("PUT", "/api/editor/tiles/a", map[string]any{
		"tile": map[string]any{"id": "a", "title": "B", "widget": "link", "href": "http://a"}, "version": Version([]byte(doc))})
	testutil.Eq(t, code, 422)
	testutil.Require(t, strings.Contains(out["error"].(string), "anchors"), out)
}

func TestSourcePlaintextRejected(t *testing.T) {
	e := newAPIEnv(t)
	code, out := e.do("GET", "/api/editor/sources/vm", nil)
	testutil.Eq(t, code, 200)
	src := out["source"].(map[string]any)
	src["headers"] = map[string]any{"Authorization": "Bearer abc"}
	code, out = e.do("PUT", "/api/editor/sources/vm", map[string]any{"source": src, "version": out["version"]})
	testutil.Eq(t, code, 422)
	msg := out["error"].(string)
	testutil.Require(t, strings.Contains(msg, "sources.vm.headers.Authorization"), msg)
	testutil.Require(t, !strings.Contains(msg, "abc"), msg)
	testutil.Eq(t, e.file("sources.yaml"), apiSources)

	// Same through create and the raw file endpoint.
	v := e.version("sources.yaml")
	code, out = e.do("POST", "/api/editor/sources", map[string]any{"name": "x1", "version": v, "source": map[string]any{
		"type": "prometheus", "url": "http://x", "headers": map[string]any{"X-Token": "abc"}}})
	testutil.Eq(t, code, 422)
	testutil.Require(t, !strings.Contains(out["error"].(string), "abc"), out)
	code, out = e.do("PUT", "/api/editor/files/sources.yaml", map[string]any{"version": v,
		"content": "sources:\n  vm:\n    type: prometheus\n    url: http://u:abc@vm\n"})
	testutil.Eq(t, code, 422)
	testutil.Require(t, !strings.Contains(out["error"].(string), "abc"), out)
	testutil.Eq(t, e.file("sources.yaml"), apiSources)
}

func TestSourceGetNoSecretValue(t *testing.T) {
	e := newAPIEnv(t) // do() fails on any response containing the value
	_, out := e.do("GET", "/api/editor/sources/vm", nil)
	h := out["source"].(map[string]any)["headers"].(map[string]any)
	testutil.Eq(t, h["Authorization"], "Bearer ${EZDASH_SECRET_T}")
	_, out = e.do("GET", "/api/editor/files/sources.yaml", nil)
	testutil.Require(t, strings.Contains(out["content"].(string), "${EZDASH_SECRET_T}"), out)
	e.do("GET", "/api/editor/sources", nil)
	e.do("GET", "/api/editor/schema", nil)
	e.do("GET", "/api/editor/history/sources.yaml", nil)

	// A config error that would echo the resolved value is redacted: the URL
	// takes the secret and is then invalid.
	v := e.version("sources.yaml")
	code, _ := e.do("PUT", "/api/editor/sources/vm", map[string]any{"version": v, "source": map[string]any{
		"type": "prometheus", "url": "${EZDASH_SECRET_T}"}})
	testutil.Require(t, code == 422 || code == 200, code)
	code, _ = e.do("PUT", "/api/editor/files/sources.yaml", map[string]any{"version": e.version("sources.yaml"),
		"content": "sources:\n  vm:\n    type: [${EZDASH_SECRET_T}]\n"})
	testutil.Eq(t, code, 422)
}

func TestSourceOps(t *testing.T) {
	e := newAPIEnv(t)
	code, out := e.do("GET", "/api/editor/sources", nil)
	testutil.Eq(t, code, 200)
	testutil.Eq(t, len(out["names"].([]any)), 2)
	v := out["version"].(string)

	newSrc := map[string]any{"type": "prometheus", "url": "http://new:8428"}
	for _, bad := range []string{"", "Bad", "-x", "a/b", "a.b", strings.Repeat("a", 64)} {
		code, _ = e.do("POST", "/api/editor/sources", map[string]any{"name": bad, "source": newSrc, "version": v})
		testutil.Require(t, code == 400, bad, " -> ", code)
	}
	code, out = e.do("POST", "/api/editor/sources", map[string]any{"name": "vm", "source": newSrc, "version": v})
	testutil.Eq(t, code, 409)
	testutil.Eq(t, out["error"], "source exists")
	code, out = e.do("POST", "/api/editor/sources", map[string]any{"name": "new_1", "source": newSrc, "version": v})
	testutil.Eq(t, code, 201)
	v = out["version"].(string)

	// Existing hand-written names that do not match the create pattern work.
	code, out = e.do("GET", "/api/editor/sources/Legacy.Name", nil)
	testutil.Eq(t, code, 200)
	src := out["source"].(map[string]any)
	src["url"] = "http://legacy2:8428"
	code, out = e.do("PUT", "/api/editor/sources/Legacy.Name", map[string]any{"source": src, "version": v})
	testutil.Eq(t, code, 200)
	v = out["version"].(string)
	testutil.Require(t, strings.Contains(e.file("sources.yaml"), "legacy2"), e.file("sources.yaml"))
	code, out = e.do("DELETE", "/api/editor/sources/Legacy.Name?version="+v, nil)
	testutil.Eq(t, code, 200)
	testutil.Require(t, !strings.Contains(e.file("sources.yaml"), "Legacy"), e.file("sources.yaml"))
	code, _ = e.do("GET", "/api/editor/sources/Legacy.Name", nil)
	testutil.Eq(t, code, 404)
	code, _ = e.do("DELETE", "/api/editor/sources/nope?version="+out["version"].(string), nil)
	testutil.Eq(t, code, 404)
}

func TestFileNameTraversal(t *testing.T) {
	e := newAPIEnv(t)
	for _, p := range []string{
		"/api/editor/files/..%2Fetc%2Fpasswd",
		"/api/editor/files/scripts%2Fx.sh",
		"/api/editor/files/.history",
		"/api/editor/files/ezdash.yml",
		"/api/editor/history/..%2Fezdash.yaml",
		"/api/editor/history/dashboard.yaml/..%2F..%2Fezdash.yaml",
	} {
		code, _ := e.do("GET", p, nil)
		testutil.Require(t, code == 404, p, " -> ", code)
	}
	code, _ := e.do("PUT", "/api/editor/files/..%2Fx.yaml", map[string]any{"content": "a: 1\n", "version": Version(nil)})
	testutil.Eq(t, code, 404)
	_, err := os.Stat(filepath.Join(filepath.Dir(e.dir), "x.yaml"))
	testutil.Require(t, os.IsNotExist(err), "file written outside")
}

func TestHistoryRestoreFlow(t *testing.T) {
	e := newAPIEnv(t)
	orig := e.file("dashboard.yaml")
	v := e.version("dashboard.yaml")
	for _, title := range []string{"A1", "A2"} {
		code, out := e.do("PUT", "/api/editor/files/dashboard.yaml", map[string]any{
			"content": strings.Replace(orig, "title: L", "title: "+title, 1), "version": v})
		testutil.Eq(t, code, 200)
		v = out["version"].(string)
	}
	code, out := e.do("GET", "/api/editor/history/dashboard.yaml", nil)
	testutil.Eq(t, code, 200)
	entries := out["entries"].([]any)
	testutil.Eq(t, len(entries), 2)
	oldest := entries[1].(map[string]any)
	testutil.Eq(t, oldest["version"], Version([]byte(orig)))
	id := oldest["id"].(string)

	code, out = e.do("GET", "/api/editor/history/dashboard.yaml/"+id, nil)
	testutil.Eq(t, code, 200)
	testutil.Eq(t, out["content"], orig)
	testutil.Eq(t, out["version"], v)

	code, _ = e.do("GET", "/api/editor/history/dashboard.yaml/20260101T000000.000000000Z-0000000000000000", nil)
	testutil.Eq(t, code, 404)
	code, _ = e.do("POST", "/api/editor/history/dashboard.yaml/"+id+"/restore", map[string]any{"version": "0000000000000000"})
	testutil.Eq(t, code, 409)
	code, out = e.do("POST", "/api/editor/history/dashboard.yaml/"+id+"/restore", map[string]any{"version": v})
	testutil.Eq(t, code, 200)
	testutil.Eq(t, e.file("dashboard.yaml"), orig)
	testutil.Eq(t, out["version"], Version([]byte(orig)))
}

func TestRawFileInvalid(t *testing.T) {
	e := newAPIEnv(t)
	code, out := e.do("GET", "/api/editor/files/dashboard.yaml", nil)
	testutil.Eq(t, code, 200)
	testutil.Eq(t, out["name"], "dashboard.yaml")
	testutil.Eq(t, out["content"], apiDashboard)
	v := out["version"].(string)
	code, out = e.do("PUT", "/api/editor/files/dashboard.yaml", map[string]any{"content": "pages: [\n  - name: x\n", "version": v})
	testutil.Eq(t, code, 422)
	testutil.Require(t, out["error"] != "", out)
	testutil.Eq(t, e.file("dashboard.yaml"), apiDashboard)
	code, _ = e.do("PUT", "/api/editor/files/dashboard.yaml", map[string]any{"content": "a: 1\n---\nb: 2\n", "version": v})
	testutil.Eq(t, code, 422)
	testutil.Eq(t, e.file("dashboard.yaml"), apiDashboard)
}

func TestSchemaEndpoint(t *testing.T) {
	e := newAPIEnv(t)
	code, out := e.do("GET", "/api/editor/schema", nil)
	testutil.Eq(t, code, 200)
	testutil.Require(t, out["tile"] != nil, "tile schema")
	testutil.Require(t, out["sources"].(map[string]any)["prometheus"] != nil, "prometheus schema")
	testutil.Eq(t, out["sourceTypes"].([]any)[0], "prometheus")
	code, _ = e.do("GET", "/api/editor/unknown", nil)
	testutil.Eq(t, code, 404)
}
