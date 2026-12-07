package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestTemplateSecretParams(t *testing.T) {
	s, ok := TemplateSecretParams("", "zabbix-host")
	testutil.Require(t, ok)
	testutil.Eq(t, s, map[string]bool{"token": true})

	dir := t.TempDir()
	testutil.Require(t, os.MkdirAll(filepath.Join(dir, "widgets"), 0o755) == nil)
	testutil.Require(t, os.WriteFile(filepath.Join(dir, "widgets", "zabbix-host.yaml"), []byte(
		"ezdash_template: 1\nparams:\n  key: {secret: true}\n  host: {}\ntile: {widget: link}\n"), 0o644) == nil)
	testutil.Require(t, os.WriteFile(filepath.Join(dir, "widgets", "broken.yaml"), []byte("nope: 1\n"), 0o644) == nil)
	s, ok = TemplateSecretParams(dir, "zabbix-host") // user file overrides the built-in
	testutil.Require(t, ok)
	testutil.Eq(t, s, map[string]bool{"key": true})
	s, ok = TemplateSecretParams(dir, "netdata-host") // built-in fallback
	testutil.Require(t, ok)
	testutil.Eq(t, s, map[string]bool{"token": true})
	for _, n := range []string{"broken", "missing", "../x", ""} {
		_, ok = TemplateSecretParams(dir, n)
		testutil.Eq(t, ok, false)
	}
}

func TestTemplateRejectsScriptSource(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		testutil.Require(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755) == nil)
		testutil.Require(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644) == nil)
	}
	write("sources.yaml", "sources: {}\n")
	write("widgets/runner.yaml", "ezdash_template: 1\nparams:\n  kind: {default: netdata}\nsources:\n  s: {type: \"{{kind}}\", url: http://x}\ntile: {widget: stat, values: [{source: s, query: q}]}\n")
	write("dashboard.yaml", "pages:\n  - groups:\n      - tiles:\n          - template: runner\n")
	_, err := LoadWith(dir, testResolver(t))
	testutil.Require(t, err == nil, err) // netdata is fine

	write("dashboard.yaml", "pages:\n  - groups:\n      - tiles:\n          - template: runner\n            params: {kind: script}\n")
	_, err = LoadWith(dir, testResolver(t))
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "templates cannot define script sources"), err)
}
