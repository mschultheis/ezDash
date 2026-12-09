package schema

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
	"gopkg.in/yaml.v3"
)

func TestSchemaFilesUpToDate(t *testing.T) {
	testutil.Eq(t, Names(), []string{"dashboard", "ezdash", "sources", "template"})
	for _, n := range Names() {
		s, ok := File(n)
		testutil.Require(t, ok, n)
		testutil.Eq(t, s["$schema"], "https://json-schema.org/draft/2020-12/schema")
		testutil.Eq(t, s["$id"], "https://ezdash.dev/schema/"+n+".schema.json")
		want, ok := FileJSON(n)
		testutil.Require(t, ok, n)
		got, err := os.ReadFile(filepath.Join("..", "..", "schema", n+".schema.json"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("schema/%s.schema.json is stale; run: go run ./cmd/ezdash schema -out schema", n)
		}
	}
	_, ok := File("nope")
	testutil.Eq(t, ok, false)
}

func loadYAML(t *testing.T, path string) any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if doc == nil {
		doc = map[string]any{}
	}
	return doc
}

func TestExamplesValidate(t *testing.T) {
	var files []string
	for _, g := range []string{"../../examples/config/*.yaml", "../../examples/dev/*.yaml", "../config/testdata/valid/*.yaml"} {
		m, err := filepath.Glob(g)
		if err != nil {
			t.Fatal(err)
		}
		testutil.Require(t, len(m) > 0, g)
		files = append(files, m...)
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".yaml")
		s, ok := File(name)
		testutil.Require(t, ok, f)
		if errs := Validate(s, loadYAML(t, f)); len(errs) > 0 {
			t.Errorf("%s: %v", f, errs)
		}
	}
}

func doc(t *testing.T, y string) any {
	t.Helper()
	var d any
	if err := yaml.Unmarshal([]byte(y), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSchemaRejects(t *testing.T) {
	tile := func(body string) string {
		return "pages:\n- groups:\n  - tiles:\n    - widget: link\n" + body
	}
	cases := []struct{ file, yaml, want string }{
		{"dashboard", tile("      foo: 1\n"), `pages[0].groups[0].tiles[0]: unknown property "foo"`},
		{"dashboard", tile("      size: 9x1\n"), `pages[0].groups[0].tiles[0].size:`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - widget: chart\n", `pages[0].groups[0].tiles[0].widget:`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - title: x\n", `missing required property "widget"`},
		{"dashboard", tile("      interval: soon\n"), `.interval:`},
		{"dashboard", tile("      href: javascript:alert(1)\n"), `.href:`},
		{"sources", "sources:\n  vm:\n    url: http://x\n", `sources.vm:`},
		{"sources", "sources:\n  vm:\n    type: prometheus\n", `sources.vm: missing required property "url"`},
		{"sources", "sources:\n  vm:\n    type: influx\n    url: http://x\n", `sources.vm`},
		{"ezdash", "auth:\n  mode: login\n", `auth.mode:`},
		{"ezdash", "history:\n  retention: 1w\n", `history.retention:`},
		{"ezdash", "history:\n  enabled: yes please\n", `history.enabled:`},
		{"ezdash", "history:\n  keep: 1d\n", `history: unknown property "keep"`},
		{"ezdash", "metrics:\n  public: maybe\n", `metrics.public:`},
		{"ezdash", "metrics:\n  port: 1\n", `metrics: unknown property "port"`},
		{"sources", "sources:\n  z:\n    type: zabbix\n    url: http://z\n", `sources.z: missing required property "token"`},
		{"sources", "sources:\n  s:\n    type: script\n    command: a.sh\n    url: http://x\n", `sources.s: unknown property "url"`},
		{"sources", "sources:\n  s:\n    type: script\n", `sources.s: missing required property "command"`},
		{"sources", "sources:\n  s:\n    type: script\n    command: a.sh\n    env:\n      bad-name: x\n", `sources.s.env: property name "bad-name"`},
		{"sources", "sources:\n  h:\n    type: http\n    url: http://x\n    method: PUT\n", `sources.h.method:`},
		{"sources", "sources:\n  p:\n    type: prometheus\n    url: http://x\n    command: a.sh\n", `sources.p: unknown property "command"`},
		{"sources", "sources:\n  n:\n    type: netdata\n    url: http://x\n    method: GET\n", `sources.n: unknown property "method"`},
		{"dashboard", tile("      template: zabbix-host\n"), `property "template" is not allowed here`},
		{"dashboard", tile("      params: {a: b}\n"), `property "params" is not allowed here`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - params: {a: b}\n", `missing required property "template"`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - widget: stat\n      template: x\n", `property "template" is not allowed here`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - widget: chart\n", `does not match any of the 3 allowed schemas`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - template: x\n      values: []\n", `property "values" is not allowed here`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - template: Bad_Name\n", `.template:`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - template: x\n      params: {a: [1]}\n", `.params.a:`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - widget: stat\n      values: [{source: a, query: q}, {source: a, query: q}, {source: a, query: q}, {source: a, query: q}]\n", `.values: must have at most 3 items`},
		{"template", "description: x\n", `missing required property "ezdash_template"`},
		{"template", "ezdash_template: 2\ntile: {widget: stat}\n", `ezdash_template:`},
		{"template", "ezdash_template: 1\nparams:\n  Bad: {}\ntile: {widget: stat}\n", `params: property name "Bad"`},
		{"template", "ezdash_template: 1\nparams:\n  a: {secret: 1}\ntile: {widget: stat}\n", `params.a.secret:`},
		{"template", "ezdash_template: 1\nsources:\n  s: {type: zabbix}\ntile: {widget: stat}\n", `sources.s: missing required property "url"`},
		{"template", "ezdash_template: 1\ntile: {widget: stat, id: x}\n", `tile: unknown property "id"`},
		{"template", "ezdash_template: 1\nsources:\n  s: {type: script, url: http://x}\ntile: {widget: stat}\n", `sources.s.type: must be one of http, influxdb, netdata, prometheus, zabbix`},
		{"template", "ezdash_template: 1\ntile: {title: x}\n", `tile: missing required property "widget"`},
		{"ezdash", "auth:\n  public_view: 1\n", `auth.public_view:`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - widget: stat\n      values: [{source: a, query: q, when: x}]\n", `unknown property "when"`},
		{"template", "ezdash_template: 1\ntile: {widget: stat, values: [{source: a, query: q, if: x}]}\n", `unknown property "if"`},
		{"template", "ezdash_template: 1\nsources:\n  s: {type: http, url: u, insecure_tls: 1}\ntile: {widget: stat}\n", `sources.s.insecure_tls:`},
		{"template", "ezdash_template: 1\nmeta: {category: foo}\ntile: {widget: stat}\n", `meta.category:`},
		{"template", "ezdash_template: 1\nmeta: {hints: {teapot: x}}\ntile: {widget: stat}\n", `meta.hints: property name "teapot"`},
		{"template", "ezdash_template: 1\nmeta: {backend: graphite}\ntile: {widget: stat}\n", `meta.backend:`},
		{"template", "ezdash_template: 1\ntile: {widget: stat, icon_color: brand}\n", `tile: unknown property "icon_color"`},
		{"dashboard", "pages:\n- groups:\n  - tiles:\n    - widget: link\n      icon_color: red\n", `.icon_color:`},
		{"ezdash", "icon_style: red\n", `icon_style:`},
		{"ezdash", "icons: {remote_base: http://x}\n", `icons.remote_base:`},
	}
	for _, c := range cases {
		s, _ := File(c.file)
		errs := Validate(s, doc(t, c.yaml))
		if !strings.Contains(strings.Join(errs, "\n"), c.want) {
			t.Errorf("%s %q: want error containing %q, got %v", c.file, c.yaml, c.want, errs)
		}
	}
}

func TestTemplateM5FieldsAccepted(t *testing.T) {
	s, _ := File("template")
	y := "ezdash_template: 1\nsources:\n  s: {type: http, url: \"{{url}}\", method: POST, body: \"{{b}}\", insecure_tls: true}\n" +
		"tile:\n  widget: timeseries\n  values: [{source: s, query: q, when: \"{{e}}\"}]\n  series: [{source: s, query: q, when: \"{{e}}\"}]\n"
	errs := Validate(s, doc(t, y))
	testutil.Require(t, len(errs) == 0, errs)
}

func TestSecretMarked(t *testing.T) {
	src, ok := Source("prometheus")
	testutil.Require(t, ok)
	h := src["properties"].(map[string]any)["headers"].(map[string]any)
	testutil.Eq(t, h["x-ezdash-secret-keys"], `(?i)authorization|token|key|secret|pass|cookie|auth`)
	regexp.MustCompile(h["x-ezdash-secret-keys"].(string))

	s, _ := File("ezdash")
	ph := s["properties"].(map[string]any)["auth"].(map[string]any)["properties"].(map[string]any)["login"].(map[string]any)["properties"].(map[string]any)["password_hash"].(map[string]any)
	testutil.Eq(t, ph["x-ezdash-secret"], true)
	testutil.Eq(t, SourceTypes(), []string{"http", "influxdb", "netdata", "prometheus", "script", "zabbix"})
	for _, typ := range []string{"zabbix", "netdata"} {
		s, _ := Source(typ)
		testutil.Eq(t, s["properties"].(map[string]any)["token"].(map[string]any)["x-ezdash-secret"], true)
	}
	var has bool
	sc, _ := Source("script")
	testutil.Eq(t, sc["x-ezdash-readonly"], true)
	_, has = sc["properties"].(map[string]any)["env"].(map[string]any)["x-ezdash-secret-keys"]
	testutil.Eq(t, has, false)
	tp := Tile()["properties"].(map[string]any)
	_, has = tp["params"].(map[string]any)["x-ezdash-secret-keys"]
	testutil.Eq(t, has, false)
	_, ok = Source("nope")
	testutil.Eq(t, ok, false)
}

func TestTileWidgetsAndLabels(t *testing.T) {
	props := Tile()["properties"].(map[string]any)
	for name, want := range map[string]string{"title": "Title", "size": "Size", "widget": "Widget type",
		"interval": "Interval", "range": "Range", "href": "Link", "icon": "Icon"} {
		testutil.Eq(t, props[name].(map[string]any)["x-ezdash-label"], want)
	}
	testutil.Eq(t, props["series"].(map[string]any)["x-ezdash-widgets"], []any{"timeseries"})
	testutil.Eq(t, props["sparkline"].(map[string]any)["x-ezdash-widgets"], []any{"stat", "list"})
	testutil.Eq(t, props["values"].(map[string]any)["x-ezdash-widgets"], []any{"stat", "list"})
	testutil.Eq(t, props["widget"].(map[string]any)["enum"], []any{"stat", "timeseries", "status", "link", "list"})
	testutil.Eq(t, props["template"].(map[string]any)["type"], "string")
	testutil.Eq(t, props["params"].(map[string]any)["type"], "object")
	_, has := props["title"].(map[string]any)["x-ezdash-widgets"]
	testutil.Eq(t, has, false)
}

func TestValidateKeywords(t *testing.T) {
	s := map[string]any{
		"type": "object", "required": []any{"n"},
		"properties": map[string]any{
			"n": map[string]any{"type": "integer", "minimum": 1, "maximum": 3},
			"e": map[string]any{"enum": []any{"a", "b"}},
			"l": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 1},
			"m": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "boolean"}},
			"r": map[string]any{"$ref": "#/$defs/x"},
			"o": map[string]any{"oneOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "number"}}},
		},
		"additionalProperties": false,
		"$defs":                map[string]any{"x": map[string]any{"type": "string", "pattern": "^a+$"}},
	}
	ok := map[string]any{"n": 2, "e": "a", "l": []any{"x"}, "m": map[string]any{"k": true}, "r": "aa", "o": 1.5}
	testutil.Eq(t, len(Validate(s, ok)), 0)
	bad := map[string]any{"n": 4, "e": "c", "l": []any{1, 2}, "m": map[string]any{"k": 1}, "r": "b", "o": true, "z": 1}
	out := strings.Join(Validate(s, bad), "\n")
	for _, w := range []string{"n:", "e:", "l[0]:", "l:", "m.k:", "r:", "o:", `unknown property "z"`} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in\n%s", w, out)
		}
	}
	testutil.Require(t, len(Validate(s, map[string]any{})) == 1)
	testutil.Require(t, len(Validate(s, "x")) == 1)
	testutil.Require(t, len(Validate(s, map[string]any{"n": 1.5})) == 1)
	multi := map[string]any{"type": []any{"string", "number"}}
	testutil.Eq(t, len(Validate(multi, 3)), 0)
	testutil.Eq(t, len(Validate(multi, "x")), 0)
	testutil.Eq(t, Validate(multi, true), []string{"(root): must be string or number, got boolean"})
}

func TestNullIsAbsent(t *testing.T) {
	for file, y := range map[string]string{
		"sources":   "sources:\n",
		"dashboard": "pages:\n- groups:\n  - tiles:\n",
		"ezdash":    "auth:\n",
	} {
		s, _ := File(file)
		testutil.Eq(t, Validate(s, doc(t, y)), []string(nil))
	}
	s, _ := File("dashboard")
	testutil.Require(t, len(Validate(s, doc(t, "pages: 3\n"))) == 1)
	// href pattern has no RE2-only syntax
	testutil.Require(t, !strings.Contains(hrefPattern, "(?"))
	s, _ = File("dashboard")
	testutil.Eq(t, len(Validate(s, doc(t, "pages:\n- groups:\n  - tiles:\n    - widget: link\n      href: HTTPS://x.y\n"))), 0)
}

func TestBuiltinTemplatesValidate(t *testing.T) {
	m, err := filepath.Glob("../config/widgets/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	testutil.Require(t, len(m) >= 2, m)
	s, ok := File("template")
	testutil.Require(t, ok)
	for _, f := range m {
		if errs := Validate(s, loadYAML(t, f)); len(errs) > 0 {
			t.Errorf("%s: %v", f, errs)
		}
	}
}

func TestTemplateTilesValidate(t *testing.T) {
	s, _ := File("dashboard")
	for _, y := range []string{
		"pages:\n- groups:\n  - tiles:\n    - template: zabbix-host\n      params: {url: http://z, token: \"${EZDASH_SECRET_T}\", host: web1}\n      title: Web\n      size: 4x2\n",
		"pages:\n- groups:\n  - tiles:\n    - template: my-svc\n      params: {host: web1, port: 8080, ratio: 0.5, tls: true}\n",
		"pages:\n- groups:\n  - tiles:\n    - widget: list\n      values: [{source: a, query: q}, {source: a, query: q}, {source: a, query: q}, {source: a, query: q}]\n",
	} {
		testutil.Eq(t, Validate(s, doc(t, y)), []string(nil))
	}
}

func TestValidatePropertyNamesAndFalse(t *testing.T) {
	s := map[string]any{
		"type":          "object",
		"propertyNames": map[string]any{"pattern": "^[a-z]+$"},
		"properties":    map[string]any{"no": false},
	}
	out := strings.Join(Validate(s, map[string]any{"ok": 1, "Bad": 1, "no": 1}), "\n")
	testutil.Require(t, strings.Contains(out, `property name "Bad"`), out)
	testutil.Require(t, strings.Contains(out, `property "no" is not allowed here`), out)
	testutil.Require(t, !strings.Contains(out, `"ok"`), out)
}

func TestSchemaM5(t *testing.T) {
	tp := Tile()["properties"].(map[string]any)
	for _, n := range []string{"mobile", "keywords"} {
		_, ok := tp[n]
		testutil.Require(t, ok, n)
	}
	ez, _ := File("ezdash")
	_, ok := ez["properties"].(map[string]any)["search"]
	testutil.Require(t, ok, "search")
	d, _ := File("dashboard")
	_, ok = d["properties"].(map[string]any)["kiosks"]
	testutil.Require(t, ok, "kiosks")

	good := "pages:\n- name: Home\n  groups:\n  - tiles:\n    - {widget: link, keywords: [nas], mobile: {size: 3x1, hide: false}}\n" +
		"kiosks:\n  rack: {pages: [Home], interval: 20s, pause: 60s, detail_timeout: 30s, rows: 4}\n"
	testutil.Eq(t, Validate(d, doc(t, good)), []string(nil))
	e, _ := File("ezdash")
	testutil.Eq(t, Validate(e, doc(t, "search: {url: \"https://x/?q={q}\"}\n")), []string(nil))

	tile := func(body string) string {
		return "pages:\n- groups:\n  - tiles:\n    - widget: link\n" + body
	}
	for _, c := range []struct{ yaml, want string }{
		{tile("      mobile: {size: 7x1}\n"), "mobile.size:"},
		{tile("      mobile: {foo: 1}\n"), `mobile: unknown property "foo"`},
		{tile("      keywords: [a, b, c, d, e, f, g, h, i, j, k]\n"), "keywords:"},
		{"kiosks:\n  rack: {rows: 13}\n", "kiosks.rack.rows:"},
		{"kiosks:\n  Rack: {}\n", "Rack"},
		{"kiosks:\n  rack: {interval: soon}\n", "kiosks.rack.interval:"},
	} {
		errs := strings.Join(Validate(d, doc(t, c.yaml)), "\n")
		testutil.Require(t, strings.Contains(errs, c.want), c.yaml, " -> ", errs)
	}
}

func TestLoginAndBasicAuthSchema(t *testing.T) {
	const login = `login: {path: /api/auth, method: POST, body: "{\"password\":\"x\"}", headers: {Content-Type: application/json}, ` +
		`session: "$.session.sid", send_as: {header: X-FTL-SID}, ttl: 20m, logout: {path: /api/auth, method: DELETE}}`
	src, _ := File("sources")
	errs := Validate(src, doc(t, "sources:\n  ph:\n    type: http\n    url: http://ph\n    "+login+"\n"+
		"  opn:\n    type: http\n    url: http://opn\n    basic_auth: {user: \"\", password: \"${EZDASH_SECRET_P}\"}\n"))
	testutil.Require(t, len(errs) == 0, errs)
	tpl, _ := File("template")
	errs = Validate(tpl, doc(t, "ezdash_template: 1\nsources:\n  s: {type: http, url: \"{{url}}\", "+login+
		", basic_auth: {user: \"{{u}}\", password: \"{{pw}}\"}}\ntile: {widget: stat}\n"))
	testutil.Require(t, len(errs) == 0, errs)

	for _, c := range []struct{ file, yaml, want string }{
		{"sources", "sources:\n  s: {type: http, url: u, login: {path: /a, session: $.x, send_as: {header: X}, cookie: c}}\n", `sources.s.login: unknown property "cookie"`},
		{"sources", "sources:\n  s: {type: http, url: u, login: {path: /a, session: $.x, send_as: {header: X, query: q}}}\n", `sources.s.login.send_as: matches more than one`},
		{"sources", "sources:\n  s: {type: http, url: u, login: {path: /a, session: $.x, send_as: {}}}\n", `sources.s.login.send_as:`},
		{"sources", "sources:\n  s: {type: http, url: u, login: {path: /a, session: $.x, send_as: {header: X}, logout: {path: /a, method: PUT}}}\n", `sources.s.login.logout.method:`},
		{"sources", "sources:\n  s: {type: http, url: u, basic_auth: {user: u, pass: p}}\n", `sources.s.basic_auth: unknown property "pass"`},
		{"template", "ezdash_template: 1\nsources:\n  s: {type: http, url: u, login: {path: /a, session: $.x, send_as: {header: X}, sid: x}}\ntile: {widget: stat}\n", `sources.s.login: unknown property "sid"`},
		{"template", "ezdash_template: 1\nsources:\n  s: {type: http, url: u, basic_auth: {usr: x}}\ntile: {widget: stat}\n", `sources.s.basic_auth: unknown property "usr"`},
	} {
		s, _ := File(c.file)
		errs := Validate(s, doc(t, c.yaml))
		if !strings.Contains(strings.Join(errs, "\n"), c.want) {
			t.Errorf("%s %q: want error containing %q, got %v", c.file, c.yaml, c.want, errs)
		}
	}
}
