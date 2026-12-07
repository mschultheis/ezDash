package config

import (
	"os"
	"path/filepath"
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
