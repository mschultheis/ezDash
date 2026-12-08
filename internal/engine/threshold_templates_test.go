package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
)

// TestTemplateCountThresholdsFireAtOne: thresholds compare strictly, so a
// count meant as "any" must use 0. One degraded volume, one out-of-sync app,
// one firing alert etc. must already change the status.
func TestTemplateCountThresholdsFireAtOne(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("sources.yaml", "sources: {}\n")
	write("dashboard.yaml", `pages:
  - name: P
    groups:
      - name: G
        tiles:
          - { id: lh, template: longhorn, params: { url: "http://lh" } }
          - { id: argo, template: argocd, params: { url: "http://argo", token: "${EZDASH_SECRET_T}" } }
          - { id: gf, template: grafana-alerts, params: { url: "http://gf", token: "${EZDASH_SECRET_T}" } }
          - { id: ts, template: tailscale, params: { url: "http://ts", token: "${EZDASH_SECRET_T}" } }
`)
	c, err := config.LoadWith(dir, secrets.Resolver{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"lh/Degraded": StatusWarn, "argo/OutOfSync": StatusWarn, "argo/Degraded": StatusError,
		"gf/Firing": StatusError, "gf/Pending": StatusWarn, "ts/Updates": StatusWarn,
	}
	one := 1.0
	for _, tl := range c.Pages[0].Groups[0].Tiles {
		for _, b := range tl.Values {
			k := tl.ID + "/" + b.Label
			w, ok := want[k]
			if !ok {
				continue
			}
			delete(want, k)
			if got := valueStatus(b, &one); got != w {
				t.Errorf("%s: count 1 gives %q, want %q", k, got, w)
			}
		}
	}
	for k := range want {
		t.Errorf("%s: binding not found", k)
	}
}
