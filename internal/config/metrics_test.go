package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func loadMetricsYAML(t *testing.T, extra string) (Metrics, error) {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"dashboard.yaml", "sources.yaml"} {
		b, err := os.ReadFile(filepath.Join("testdata", "m2-valid", f))
		testutil.Require(t, err == nil, err)
		testutil.Require(t, os.WriteFile(filepath.Join(dir, f), b, 0o600) == nil, "write")
	}
	b, err := os.ReadFile(filepath.Join("testdata", "m2-valid", "ezdash.yaml"))
	testutil.Require(t, err == nil, err)
	testutil.Require(t, os.WriteFile(filepath.Join(dir, "ezdash.yaml"), append(b, []byte("\n"+extra)...), 0o600) == nil, "write")
	c, err := LoadWith(dir, testResolver(t))
	if err != nil {
		return Metrics{}, err
	}
	return c.Settings.Metrics, nil
}

func TestMetricsSettings(t *testing.T) {
	m, err := loadMetricsYAML(t, "")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, m, Metrics{})
	m, err = loadMetricsYAML(t, "metrics:\n  enabled: false\n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, m, Metrics{Disabled: true})
	m, err = loadMetricsYAML(t, "metrics:\n  public: true\n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, m, Metrics{Public: true})
	_, err = loadMetricsYAML(t, "metrics:\n  foo: 1\n")
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "ezdash.yaml") && strings.Contains(err.Error(), "foo"), err)
}
