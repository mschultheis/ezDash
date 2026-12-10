package templatetest

import (
	"slices"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/icons"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// noIcon lists built-in templates that have no bundled icon on purpose.
// opendtu and zigbee2mqtt have no icon with a licence that allows bundling
// (zigbee2mqtt's is a badge that renders as a blob in the mono mask).
// speedtest-tracker has only a PNG in homarr-labs/dashboard-icons, and the
// bundled set is SVG only. komodo's SVG only wraps an embedded 115 KB raster
// image, which renders as a blob in the mono mask.
var noIcon = map[string]bool{"nfsensei": true, "opendtu": true, "zigbee2mqtt": true, "speedtest-tracker": true, "komodo": true}

// TestBuiltinMetaComplete requires name, category, icon, docs and verified on
// every built-in template.
func TestBuiltinMetaComplete(t *testing.T) {
	list, errs := config.ListTemplates(t.TempDir())
	testutil.Require(t, len(errs) == 0, errs)
	testutil.Require(t, len(list) >= 18, len(list))
	for _, ti := range list {
		t.Run(ti.Name, func(t *testing.T) {
			testutil.Require(t, ti.Title != "", "meta.name missing")
			testutil.Require(t, slices.Contains(config.Categories, ti.Category), "meta.category", ti.Category)
			if noIcon[ti.Name] {
				testutil.Eq(t, ti.Icon, "")
			} else {
				testutil.Require(t, icons.Has(ti.Icon), "icon not bundled:", ti.Icon)
			}
			testutil.Require(t, strings.HasPrefix(ti.Docs, "https://"), "meta.docs", ti.Docs)
			testutil.Require(t, slices.Contains([]string{"live", "source", "docs"}, ti.Verified), "meta.verified", ti.Verified)
		})
	}
}
