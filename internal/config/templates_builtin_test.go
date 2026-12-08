package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

// TestBuiltinTemplatesValid loads every built-in template through a dashboard
// that supplies only the required params.
func TestBuiltinTemplatesValid(t *testing.T) {
	entries, err := builtinTemplates.ReadDir("widgets")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(entries) >= 2, "expected the built-in templates")
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".yaml")
		t.Run(name, func(t *testing.T) {
			tpl, err := loadTemplate(t.TempDir(), name)
			testutil.Require(t, err == nil && tpl != nil, err)
			params := ""
			for _, p := range sortedKeys(tpl.Params) {
				switch {
				case tpl.Params[p].Secret && tpl.Params[p].Required:
					params += p + ": \"${EZDASH_SECRET_X}\", "
				case tpl.Params[p].Required && p == "url":
					params += p + ": \"http://example.invalid:1\", "
				case tpl.Params[p].Required:
					params += p + ": value, "
				}
			}
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "sources.yaml"), "sources: {}\n")
			writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
				"          - template: "+name+"\n            params: { "+strings.TrimSuffix(params, ", ")+" }\n")
			c, err := LoadWith(dir, testResolver(t))
			testutil.Require(t, err == nil, err)
			tile := c.Pages[0].Groups[0].Tiles[0]
			testutil.Require(t, tile.Widget == "stat" || tile.Widget == "list", tile.Widget)
			testutil.Require(t, len(tile.Values) >= 1, len(tile.Values))
		})
	}
}
