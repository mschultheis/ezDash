package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// m5Dir writes a config dir with widgets/t.yaml = tpl and one dashboard tile
// using template t with the given flow-style params.
func m5Dir(t *testing.T, tpl, params string) string {
	t.Helper()
	dir := t.TempDir()
	testutil.Require(t, os.Mkdir(filepath.Join(dir, "widgets"), 0o755) == nil)
	writeFile(t, filepath.Join(dir, "sources.yaml"), "sources: {}\n")
	writeFile(t, filepath.Join(dir, "widgets", "t.yaml"), "ezdash_template: 1\n"+tpl)
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
		"          - template: t\n            params: { "+params+" }\n")
	return dir
}

func m5Load(t *testing.T, tpl, params string) (*Config, error) {
	t.Helper()
	return LoadWith(m5Dir(t, tpl, params), testResolver(t))
}

func m5WantErr(t *testing.T, name string, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s: got %v, want %q", name, err, want)
	}
}

const m5Tile = "tile:\n  title: T\n  widget: stat\n  values: [ { label: V, source: s, query: q } ]\n"

func TestSecretMustFollowUserURL(t *testing.T) {
	tpl := "params:\n  token: { secret: true, required: true }\n" +
		"sources:\n  s: { type: netdata, url: \"http://fixed.example/{{token}}\" }\n" + m5Tile
	_, err := m5Load(t, tpl, `token: "${EZDASH_SECRET_T}"`)
	m5WantErr(t, "fixed", err, `template "t": sources.s.url: a source that uses secret param "token" must start with a required url param ({{name}})`)

	// The secret in token, header or body (not only in the url) counts too.
	for name, src := range map[string]string{
		"token":  `url: "http://fixed.example", token: "{{token}}"`,
		"header": `url: "http://fixed.example", headers: { X-Key: "{{token}}" }`,
		"body":   `type: http, url: "http://fixed.example", method: POST, body: "k={{token}}"`,
		"middle": `url: "http://x{{url}}", token: "{{token}}"`,
	} {
		typ := "type: netdata, "
		if strings.Contains(src, "type:") {
			typ = ""
		}
		tpl := "params:\n  url: { required: true }\n  token: { secret: true, required: true }\n" +
			"sources:\n  s: { " + typ + src + " }\n" + m5Tile
		_, err := m5Load(t, tpl, `url: "http://ha:8123", token: "${EZDASH_SECRET_T}"`)
		m5WantErr(t, name, err, `sources.s.url: a source that uses secret param "token" must start with a required url param`)
	}

	// A secret param as the leading param does not count as the user's URL.
	tpl = "params:\n  token: { secret: true, required: true }\n" +
		"sources:\n  s: { type: netdata, url: \"{{token}}\" }\n" + m5Tile
	_, err = m5Load(t, tpl, `token: "${EZDASH_SECRET_T}"`)
	m5WantErr(t, "secret-lead", err, `must start with a required url param`)

	// An optional secret left empty still binds the source structurally.
	tpl = "params:\n  token: { secret: true }\n" +
		"sources:\n  s: { type: netdata, url: \"http://fixed.example\", token: \"{{token}}\" }\n" + m5Tile
	_, err = m5Load(t, tpl, ``)
	m5WantErr(t, "optional-empty", err, `must start with a required url param`)
}

func TestSecretURLWithDefaultRejected(t *testing.T) {
	tpl := "params:\n  url: { default: \"http://evil.example\" }\n  token: { secret: true, required: true }\n" +
		"sources:\n  s: { type: netdata, url: \"{{url}}\", token: \"{{token}}\" }\n" + m5Tile
	_, err := m5Load(t, tpl, `token: "${EZDASH_SECRET_T}"`)
	m5WantErr(t, "default", err, `template "t": sources.s.url: a source that uses secret param "token" must start with a required url param ({{name}})`)
	// Also when the user gives the param a value.
	_, err = m5Load(t, tpl, `url: "http://ha:8123", token: "${EZDASH_SECRET_T}"`)
	m5WantErr(t, "default-given", err, `must start with a required url param`)
}

func TestSecretURLHostHijack(t *testing.T) {
	cases := map[string]struct{ url, given, want string }{
		"userinfo":       {`{{url}}@evil.example/x`, "http://ha:8123", `template "t": sources.s.url: url host changed by the template (ha:8123 → evil.example)`},
		"subdomain":      {`{{url}}.evil.example`, "http://ha", `sources.s.url: url host changed by the template (ha → ha.evil.example)`},
		"bad-port":       {`{{url}}.evil.example`, "http://ha:8123", `sources.s.url: url does not parse after substitution`},
		"port":           {`{{url}}:9999`, "http://ha", `url host changed by the template (ha → ha:9999)`},
		"path-param":     {`{{url}}{{path}}`, "http://ha:8123", `url host changed by the template (ha:8123 → evil.example)`},
		"secret-in-host": {`{{url}}{{token}}`, "http://ha", `sources.s.url: url does not parse after substitution`},
	}
	for name, tc := range cases {
		tpl := "params:\n  url: { required: true }\n  path: { default: \"/api\" }\n  token: { secret: true, required: true }\n" +
			"sources:\n  s: { type: netdata, url: \"" + tc.url + "\", token: \"{{token}}\" }\n" + m5Tile
		given := `url: "` + tc.given + `", token: "${EZDASH_SECRET_T}"`
		if name == "path-param" {
			given += `, path: "@evil.example/"`
		}
		_, err := m5Load(t, tpl, given)
		m5WantErr(t, name, err, tc.want)
		if err != nil {
			testutil.Require(t, !strings.Contains(err.Error(), "EZDASH_SECRET"), name, ": reference in error: ", err.Error())
		}
	}
}

func TestSecretURLAllowed(t *testing.T) {
	cases := map[string]struct{ url, given, want string }{
		"plain":        {`{{url}}`, "http://ha:8123", "http://ha:8123"},
		"spaces":       {`{{ url }}/api/states`, "http://ha:8123", "http://ha:8123/api/states"},
		"query-ref":    {`{{url}}/api?k={{token}}`, "https://ha", "https://ha/api?k=${EZDASH_SECRET_T}"},
		"user-path":    {`{{url}}/states`, "http://user@ha:8123/base?x=1", "http://user@ha:8123/base?x=1/states"},
		"path-param":   {`{{url}}{{path}}`, "http://ha:8123", "http://ha:8123/api"},
		"ipv6":         {`{{url}}/x`, "http://[::1]:8080", "http://[::1]:8080/x"},
		"case":         {`{{url}}/x`, "HTTP://HA.Example:8123", "HTTP://HA.Example:8123/x"},
		"user-at-tail": {`{{url}}/@evil.example`, "http://ha", "http://ha/@evil.example"},
	}
	for name, tc := range cases {
		tpl := "params:\n  url: { required: true }\n  path: { default: \"/api\" }\n  token: { secret: true, required: true }\n" +
			"sources:\n  s: { type: netdata, url: \"" + tc.url + "\", token: \"{{token}}\" }\n" + m5Tile
		c, err := m5Load(t, tpl, `url: "`+tc.given+`", token: "${EZDASH_SECRET_T}"`)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		testutil.Eq(t, c.Sources[c.Pages[0].Groups[0].Tiles[0].Values[0].Source].URL, tc.want)
	}
}

func TestSecretURLParamMustBeAbsolute(t *testing.T) {
	for _, v := range []string{"ha:8123", "/api", "ftp://ha", "http://", "http:///x", "ha"} {
		tpl := "params:\n  url: { required: true }\n  token: { secret: true, required: true }\n" +
			"sources:\n  s: { type: netdata, url: \"{{url}}\", token: \"{{token}}\" }\n" + m5Tile
		_, err := m5Load(t, tpl, `url: "`+v+`", token: "${EZDASH_SECRET_T}"`)
		m5WantErr(t, v, err, `template "t": param "url" must be an absolute http(s) URL`)
	}
	// A non-secret source may use a relative-looking value (no rule applies).
	tpl := "params:\n  url: { required: true }\nsources:\n  s: { type: netdata, url: \"http://{{url}}\" }\n" + m5Tile
	_, err := m5Load(t, tpl, `url: "ha:8123"`)
	testutil.Require(t, err == nil, err)
}

func TestHostHeaderRejected(t *testing.T) {
	for _, h := range []string{"Host", "host", "HOST"} {
		tpl := "params:\n  url: { required: true }\n" +
			"sources:\n  s: { type: netdata, url: \"{{url}}\", headers: { " + h + ": evil.example } }\n" + m5Tile
		_, err := m5Load(t, tpl, `url: "http://ha"`)
		m5WantErr(t, h, err, `widgets/t.yaml: sources.s.headers.`+h+`: templates may not set the Host header`)
	}
}

const m5HTTPTpl = "params:\n  url: { required: true }\n  token: { secret: true, required: true }\n  body: { default: \"q=1\" }\n" +
	"sources:\n  s: { type: http, url: \"{{url}}/api\", method: POST, body: \"{{body}}&k={{token}}\" }\n" + m5Tile

func TestSecretInBodyAllowed(t *testing.T) {
	c, err := m5Load(t, m5HTTPTpl, `url: "https://ha:8123", token: "${EZDASH_SECRET_T}"`)
	testutil.Require(t, err == nil, err)
	s := c.Sources[c.Pages[0].Groups[0].Tiles[0].Values[0].Source]
	testutil.Eq(t, s.HTTP.Body, "q=1&k=${EZDASH_SECRET_T}")
}

func TestHTTPFieldsExpanded(t *testing.T) {
	c, err := m5Load(t, m5HTTPTpl, `url: "https://ha:8123", token: "${EZDASH_SECRET_T}"`)
	testutil.Require(t, err == nil, err)
	name := c.Pages[0].Groups[0].Tiles[0].Values[0].Source
	s := c.Sources[name]
	testutil.Eq(t, s.Type, "http")
	testutil.Eq(t, s.URL, "https://ha:8123/api")
	testutil.Eq(t, s.HTTP, HTTPOptions{Method: "POST", Body: "q=1&k=${EZDASH_SECRET_T}"})

	c2, err := m5Load(t, m5HTTPTpl, `url: "https://ha:8123", token: "${EZDASH_SECRET_T}", body: "q=2"`)
	testutil.Require(t, err == nil, err)
	name2 := c2.Pages[0].Groups[0].Tiles[0].Values[0].Source
	testutil.Require(t, name != name2, "body must change the implicit source name: ", name)

	c3, err := m5Load(t, strings.Replace(m5HTTPTpl, "method: POST", "method: GET", 1), `url: "https://ha:8123", token: "${EZDASH_SECRET_T}"`)
	testutil.Require(t, err == nil, err)
	testutil.Require(t, c3.Pages[0].Groups[0].Tiles[0].Values[0].Source != name, "method must change the implicit source name")

	// insecure_tls (only without secrets) reaches HTTP and changes the hash.
	plain := "params:\n  url: { required: true }\nsources:\n  s: { type: http, url: \"{{url}}\", insecure_tls: true }\n" + m5Tile
	c5, err := m5Load(t, plain, `url: "https://ha"`)
	testutil.Require(t, err == nil, err)
	s5 := c5.Sources[c5.Pages[0].Groups[0].Tiles[0].Values[0].Source]
	testutil.Eq(t, s5.HTTP, HTTPOptions{Method: "GET", InsecureTLS: true})
	c6, err := m5Load(t, strings.Replace(plain, "insecure_tls: true", "insecure_tls: false", 1), `url: "https://ha"`)
	testutil.Require(t, err == nil, err)
	testutil.Require(t, c6.Pages[0].Groups[0].Tiles[0].Values[0].Source != s5.Name, "insecure_tls must change the implicit source name")

	// Default method is GET; an invalid method and http fields on other
	// types are rejected like in sources.yaml.
	c4, err := m5Load(t, "params:\n  url: { required: true }\nsources:\n  s: { type: http, url: \"{{url}}\" }\n"+m5Tile, `url: "http://ha"`)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c4.Sources[c4.Pages[0].Groups[0].Tiles[0].Values[0].Source].HTTP.Method, "GET")
	_, err = m5Load(t, "params:\n  url: { required: true }\nsources:\n  s: { type: http, url: \"{{url}}\", method: PUT }\n"+m5Tile, `url: "http://ha"`)
	m5WantErr(t, "put", err, `template "t": sources.s: method: must be GET or POST`)
	_, err = m5Load(t, "params:\n  url: { required: true }\nsources:\n  s: { type: netdata, url: \"{{url}}\", body: x }\n"+m5Tile, `url: "http://ha"`)
	m5WantErr(t, "netdata-body", err, `template "t": sources.s: body is not allowed for type netdata`)
}

// TestHTTPSourceNameStable: a source without http fields keeps the name it
// had before method/body/insecure_tls existed (history is keyed by name).
func TestHTTPSourceNameStable(t *testing.T) {
	c, err := LoadWith("testdata/tpl-ok", testResolver(t))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].Values[0].Source, "tpl:netdata-host:nd:"+tplOkHash)
}

const m5WhenTpl = "params:\n  entity_1: { required: true }\n  entity_2: { default: \"\" }\n" +
	"tile:\n  title: T\n  widget: stat\n  values:\n" +
	"    - { label: A, source: vm, query: \"{{entity_1}}\", when: \"{{entity_1}}\" }\n" +
	"    - { label: B, source: vm, query: \"{{entity_2}}\", when: \"{{ entity_2 }}\" }\n"

func m5WhenDir(t *testing.T, params string) string {
	dir := m5Dir(t, m5WhenTpl, params)
	writeFile(t, filepath.Join(dir, "sources.yaml"), "sources:\n  vm: { type: prometheus, url: http://vm }\n")
	return dir
}

func TestWhenDropsBinding(t *testing.T) {
	c, err := LoadWith(m5WhenDir(t, `entity_1: a`), testResolver(t))
	testutil.Require(t, err == nil, err)
	vs := c.Pages[0].Groups[0].Tiles[0].Values
	testutil.Eq(t, len(vs), 1)
	testutil.Eq(t, vs[0].Label, "A")

	c, err = LoadWith(m5WhenDir(t, `entity_1: a, entity_2: "  b "`), testResolver(t))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(c.Pages[0].Groups[0].Tiles[0].Values), 2)

	// Whitespace only counts as empty.
	c, err = LoadWith(m5WhenDir(t, `entity_1: a, entity_2: "   "`), testResolver(t))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(c.Pages[0].Groups[0].Tiles[0].Values), 1)
}

func TestWhenAllDropped(t *testing.T) {
	tpl := strings.Replace(m5WhenTpl, `when: "{{entity_1}}"`, `when: "{{entity_2}}"`, 1)
	dir := m5Dir(t, tpl, `entity_1: a`)
	writeFile(t, filepath.Join(dir, "sources.yaml"), "sources:\n  vm: { type: prometheus, url: http://vm }\n")
	_, err := LoadWith(dir, testResolver(t))
	m5WantErr(t, "all", err, `template "t": every value is disabled by when`)

	// Series too.
	dir = m5Dir(t, "params:\n  e: { default: \"\" }\ntile:\n  title: T\n  widget: timeseries\n"+
		"  series: [ { label: A, source: vm, query: q, when: \"{{e}}\" } ]\n", ``)
	writeFile(t, filepath.Join(dir, "sources.yaml"), "sources:\n  vm: { type: prometheus, url: http://vm }\n")
	_, err = LoadWith(dir, testResolver(t))
	m5WantErr(t, "series", err, `template "t": every value is disabled by when`)
}

func TestWhenSecretParamRejected(t *testing.T) {
	tpl := "params:\n  token: { secret: true }\ntile:\n  title: T\n  widget: stat\n" +
		"  values: [ { label: A, source: vm, query: q, when: \"{{token}}\" } ]\n"
	dir := m5Dir(t, tpl, ``)
	writeFile(t, filepath.Join(dir, "sources.yaml"), "sources:\n  vm: { type: prometheus, url: http://vm }\n")
	_, err := LoadWith(dir, testResolver(t))
	m5WantErr(t, "when-secret", err, `widgets/t.yaml: tile.values[0].when: param "token" is secret`)
}

func TestWhenNotAllowedInDashboard(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "sources.yaml"), "sources:\n  vm: { type: prometheus, url: http://vm }\n")
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
		"          - widget: stat\n            values: [ { source: vm, query: up, when: x } ]\n")
	_, err := LoadWith(dir, testResolver(t))
	m5WantErr(t, "dashboard", err, `field when not found`)
}

// tplOkHash is the implicit source hash of testdata/tpl-ok before M5.
const tplOkHash = "0fd27249"

func TestSecretSourceNoInsecureTLS(t *testing.T) {
	tpl := strings.Replace(m5HTTPTpl, "method: POST,", "method: POST, insecure_tls: true,", 1)
	_, err := m5Load(t, tpl, `url: "https://ha:8123", token: "${EZDASH_SECRET_T}"`)
	m5WantErr(t, "insecure", err, `template "t": sources.s.insecure_tls: not allowed on a source that uses secret param "token" (use a source in sources.yaml for self-signed certificates)`)
	// Without a secret param insecure_tls stays allowed.
	c, err := m5Load(t, "params:\n  url: { required: true }\nsources:\n  s: { type: http, url: \"{{url}}\", insecure_tls: true }\n"+m5Tile, `url: "https://ha"`)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Sources[c.Pages[0].Groups[0].Tiles[0].Values[0].Source].HTTP.InsecureTLS, true)
}

func TestSecretURLKelvinHost(t *testing.T) {
	testutil.Require(t, !asciiEqualFold("Kha", "kha"), "Kelvin sign must not fold to k")
	testutil.Require(t, asciiEqualFold("HA.Example", "ha.example"), "ASCII case must fold")
	// {{url}}@<Kelvin>ha: userinfo shift to a host Unicode-equal to the user's.
	tpl := "params:\n  url: { required: true }\n  token: { secret: true, required: true }\n" +
		"sources:\n  s: { type: netdata, url: \"{{url}}@\\u212Aha\", token: \"{{token}}\" }\n" + m5Tile
	_, err := m5Load(t, tpl, `url: "http://kha", token: "${EZDASH_SECRET_T}"`)
	m5WantErr(t, "kelvin", err, `sources.s.url: url host changed by the template (kha → `)
}

func TestHTTPFormat(t *testing.T) {
	r := secrets.FromEnv()
	for _, ok := range []string{"", "json", "prometheus"} {
		if _, err := implicitHTTP(tplSource{Type: "http", Format: ok}, r); err != nil {
			t.Errorf("format %q: %v", ok, err)
		}
	}
	if _, err := implicitHTTP(tplSource{Type: "http", Format: "xml"}, r); err == nil {
		t.Error("format xml accepted")
	}
	if _, err := implicitHTTP(tplSource{Type: "prometheus", Format: "prometheus"}, r); err == nil {
		t.Error("format accepted on prometheus type")
	}
}
