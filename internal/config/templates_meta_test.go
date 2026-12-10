package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

const metaTile = "tile:\n  title: T\n  widget: link\n"

func TestMetaDefaultsHrefAndCheck(t *testing.T) {
	tpl := "params:\n  url: { required: true }\n" +
		"meta:\n  href: \"{{url}}\"\n  check: { http: \"{{url}}/health\" }\n" + metaTile
	c, err := m5Load(t, tpl, `url: "http://svc:8080"`)
	testutil.Require(t, err == nil, err)
	tile := c.Pages[0].Groups[0].Tiles[0]
	testutil.Eq(t, tile.Href, "http://svc:8080")
	testutil.Require(t, tile.Check != nil, "check missing")
	testutil.Eq(t, tile.Check.HTTP, "http://svc:8080/health")
	testutil.Eq(t, tile.Template, "t")

	// A tile.href of the template and a dashboard override win over meta.
	dir := m5Dir(t, tpl, `url: "http://svc:8080"`)
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
		"          - template: t\n            params: { url: \"http://svc:8080\" }\n            href: https://x\n"+
		"            check: { tcp: \"svc:8080\" }\n")
	c, err = LoadWith(dir, testResolver(t))
	testutil.Require(t, err == nil, err)
	tile = c.Pages[0].Groups[0].Tiles[0]
	testutil.Eq(t, tile.Href, "https://x")
	testutil.Eq(t, tile.Check.HTTP, "")
	testutil.Eq(t, tile.Check.TCP, "svc:8080")

	tpl2 := "params:\n  url: { required: true }\nmeta:\n  href: \"{{url}}/meta\"\ntile:\n  title: T\n  widget: link\n  href: \"{{url}}/tile\"\n"
	c, err = m5Load(t, tpl2, `url: "http://svc"`)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].Href, "http://svc/tile")
}

func TestMetaUnknownCategory(t *testing.T) {
	_, err := m5Load(t, "meta:\n  category: foo\n"+metaTile, "")
	m5WantErr(t, "category", err, `meta.category: unknown category "foo"`)
	for _, c := range Categories {
		_, err := m5Load(t, "meta:\n  category: "+c+"\n"+metaTile, "")
		testutil.Require(t, err == nil, c, err)
	}
}

func TestMetaHintsUnknownClass(t *testing.T) {
	_, err := m5Load(t, "meta:\n  hints: { teapot: x }\n"+metaTile, "")
	m5WantErr(t, "hints", err, `meta.hints.teapot: unknown error class`)
}

func TestMetaVerified(t *testing.T) {
	_, err := m5Load(t, "meta:\n  verified: maybe\n"+metaTile, "")
	m5WantErr(t, "verified", err, `meta.verified`)
	_, err = m5Load(t, "meta:\n  verified: live\n"+metaTile, "")
	testutil.Require(t, err == nil, err)
}

func TestMetaSecretInHrefRejected(t *testing.T) {
	tpl := "params:\n  url: { required: true }\n  token: { secret: true, required: true }\n" +
		"meta:\n  href: \"{{url}}?k={{token}}\"\n" + metaTile
	_, err := m5Load(t, tpl, `url: "http://svc", token: "${EZDASH_SECRET_T}"`)
	m5WantErr(t, "href", err, `param "token" is secret`)

	tpl = "meta:\n  name: \"${EZDASH_SECRET_X}\"\n" + metaTile
	_, err = m5Load(t, tpl, "")
	m5WantErr(t, "name", err, errSecretFromParam)
}

func TestHintsPlaceholdersSubstituted(t *testing.T) {
	tpl := "params:\n  site: { default: default }\n" +
		"meta:\n  hints: { forbidden: \"needs read on {{site}}\" }\n" + metaTile
	c, err := m5Load(t, tpl, "")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].Hints["forbidden"], "needs read on default")
}

func TestMetaFamilyBackend(t *testing.T) {
	_, err := m5Load(t, "meta:\n  family: host\n"+metaTile, "")
	m5WantErr(t, "no backend", err, `meta.backend: required with family`)
	_, err = m5Load(t, "meta:\n  family: host\n  backend: graphite\n"+metaTile, "")
	m5WantErr(t, "unknown", err, `meta.backend: unknown backend "graphite"`)
	_, err = m5Load(t, "meta:\n  backend: zabbix\n"+metaTile, "")
	m5WantErr(t, "no family", err, `meta.family: required with backend`)
	_, err = m5Load(t, "meta:\n  family: host\n  backend: zabbix\n"+metaTile, "")
	testutil.Require(t, err == nil, err)
}

func TestListTemplatesOrigins(t *testing.T) {
	dir := t.TempDir()
	testutil.Require(t, os.Mkdir(filepath.Join(dir, "widgets"), 0o755) == nil)
	writeFile(t, filepath.Join(dir, "widgets", "argocd.yaml"), "ezdash_template: 1\n"+metaTile)
	writeFile(t, filepath.Join(dir, "widgets", "mine.yaml"), "ezdash_template: 1\ndescription: Mine\n"+
		"params:\n  b: { }\n  z: { required: true, description: Zed }\n  a: { secret: true, default: d }\n"+
		"meta:\n  name: Mine (Zabbix)\n  hints:\n    auth: use the key\n  category: media\n  icon: plex\n  docs: https://d\n  service_version: \"1.2\"\n  verified: live\n  family: host\n  backend: zabbix\n"+metaTile)
	writeFile(t, filepath.Join(dir, "widgets", "broken.yaml"), "ezdash_template: 1\nmeta:\n  category: foo\n"+metaTile)

	list, errs := ListTemplates(dir)
	testutil.Eq(t, len(errs), 1)
	testutil.Require(t, errs[0] != nil && strings.Contains(errs[0].Error(), "broken.yaml"), errs[0])
	by := map[string]TemplateInfo{}
	for _, ti := range list {
		by[ti.Name] = ti
	}
	testutil.Eq(t, by["argocd"].Origin, "user-shadows-builtin")
	testutil.Eq(t, by["mine"].Origin, "user")
	testutil.Eq(t, by["zabbix-host"].Origin, "builtin")
	_, ok := by["broken"]
	testutil.Require(t, !ok, "broken template listed")

	m := by["mine"]
	testutil.Eq(t, m.Title, "Mine (Zabbix)")
	testutil.Eq(t, m.Hints, map[string]string{"auth": "use the key"})
	testutil.Eq(t, m.Description, "Mine")
	testutil.Eq(t, m.Category, "media")
	testutil.Eq(t, m.Icon, "plex")
	testutil.Eq(t, m.Docs, "https://d")
	testutil.Eq(t, m.ServiceVersion, "1.2")
	testutil.Eq(t, m.Verified, "live")
	testutil.Eq(t, m.Family, "host")
	testutil.Eq(t, m.Backend, "zabbix")
	testutil.Eq(t, m.Params, []ParamInfo{
		{Name: "z", Description: "Zed", Required: true},
		{Name: "a", Default: "d", Secret: true},
		{Name: "b"},
	})
	for i := 1; i < len(list); i++ {
		testutil.Require(t, list[i-1].Name < list[i].Name, "not sorted", list[i-1].Name, list[i].Name)
	}

	// Without a config dir, only built-ins are listed.
	list, errs = ListTemplates(t.TempDir())
	testutil.Eq(t, len(errs), 0)
	for _, ti := range list {
		testutil.Eq(t, ti.Origin, "builtin")
	}
}

func TestUserTemplateWithoutMetaShadowsBuiltin(t *testing.T) {
	dir := m5Dir(t, metaTile, "")
	testutil.Require(t, os.WriteFile(filepath.Join(dir, "widgets", "argocd.yaml"), []byte("ezdash_template: 1\n"+metaTile), 0o644) == nil)
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
		"          - template: argocd\n")
	c, err := LoadWith(dir, testResolver(t))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].Title, "T")
	testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].Template, "argocd")
	list, _ := ListTemplates(dir)
	found := false
	for _, ti := range list {
		if ti.Name == "argocd" {
			found = true
			testutil.Eq(t, ti.Origin, "user-shadows-builtin")
			testutil.Eq(t, ti.Category, "")
		}
	}
	testutil.Require(t, found, "argocd not listed")
}

func iconDir(t *testing.T, tile, settings string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "sources.yaml"), "sources: {}\n")
	writeFile(t, filepath.Join(dir, "ezdash.yaml"), settings)
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
		"          - { widget: link, title: T"+tile+" }\n")
	return dir
}

func TestIconColor(t *testing.T) {
	for _, ic := range []string{"mono", "brand"} {
		c, err := LoadWith(iconDir(t, ", icon_color: "+ic, ""), testResolver(t))
		testutil.Require(t, err == nil, ic, err)
		testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].IconColor, ic)
	}
	c, err := LoadWith(iconDir(t, "", ""), testResolver(t))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].IconColor, "")
	testutil.Eq(t, c.Settings.IconStyle, "mono")
	testutil.Eq(t, c.Settings.Icons, IconSettings{Remote: true, RemoteBase: "https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons"})

	_, err = LoadWith(iconDir(t, ", icon_color: red", ""), testResolver(t))
	m5WantErr(t, "icon_color", err, `icon_color: must be mono or brand`)
}

func TestIconSettings(t *testing.T) {
	c, err := LoadWith(iconDir(t, "", "icon_style: brand\nicons:\n  remote: false\n  remote_base: https://icons.example/x\n"), testResolver(t))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Settings.IconStyle, "brand")
	testutil.Eq(t, c.Settings.Icons, IconSettings{Remote: false, RemoteBase: "https://icons.example/x"})

	for in, want := range map[string]string{
		"icon_style: red\n":                          `icon_style: must be mono or brand`,
		"icons: { remote_base: http://x.example }\n": `icons.remote_base: must be an absolute https URL`,
		"icons: { remote_base: /local }\n":           `icons.remote_base: must be an absolute https URL`,
	} {
		_, err := LoadWith(iconDir(t, "", in), testResolver(t))
		m5WantErr(t, in, err, want)
	}
}

func TestOptionalSecretHeaderOmitted(t *testing.T) {
	tpl := "params:\n  url: { required: true }\n  token: { secret: true, default: \"\" }\n" +
		"sources:\n  s:\n    type: http\n    url: \"{{url}}\"\n    headers:\n      Authorization: \"Bearer {{token}}\"\n      X-Static: fixed\n" +
		"tile:\n  title: T\n  widget: stat\n  values:\n    - { label: A, source: s, query: \"$.a\" }\n"
	c, err := m5Load(t, tpl, `url: "http://svc:8080"`)
	testutil.Require(t, err == nil, err)
	var h map[string]string
	for _, sc := range c.Sources {
		h = sc.Headers
	}
	testutil.Eq(t, h, map[string]string{"X-Static": "fixed"})

	c, err = m5Load(t, tpl, `url: "http://svc:8080", token: "${EZDASH_SECRET_X}"`)
	testutil.Require(t, err == nil, err)
	for _, sc := range c.Sources {
		h = sc.Headers
	}
	testutil.Eq(t, h, map[string]string{"Authorization": "Bearer ${EZDASH_SECRET_X}", "X-Static": "fixed"})
}
