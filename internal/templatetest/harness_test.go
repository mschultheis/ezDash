// Package templatetest holds tests for the built-in service templates. The
// helpers here are shared by all template test files in this package.
package templatetest

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/registry"
)

// load writes a temporary configuration directory whose dashboard holds one
// tile (dashboardTile is the YAML of that tile, unindented), sets env via
// t.Setenv, loads the configuration and builds all sources.
func load(t *testing.T, dashboardTile string, env map[string]string) (config.Tile, map[string]source.Instant) {
	t.Helper()
	for k, v := range env {
		t.Setenv(k, v)
	}
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("ezdash.yaml", "title: Test\n")
	write("sources.yaml", "sources: {}\n")
	var b strings.Builder
	b.WriteString("pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n")
	lines := strings.Split(strings.TrimRight(dashboardTile, "\n"), "\n")
	for i, l := range lines {
		pre := "          "
		if i == 0 {
			b.WriteString(pre + "- " + l + "\n")
		} else {
			b.WriteString(pre + "  " + l + "\n")
		}
	}
	write("dashboard.yaml", b.String())

	r := secrets.FromEnv()
	cfg, err := config.LoadWith(dir, r)
	if err != nil {
		t.Fatalf("config load: %v", err)
	}
	srcs := map[string]source.Instant{}
	for name, sc := range cfg.Sources {
		s, err := registry.New(sc, r)
		if err != nil {
			t.Fatalf("source %s: %v", name, err)
		}
		srcs[name] = s
	}
	return cfg.Pages[0].Groups[0].Tiles[0], srcs
}

// values runs every binding of the tile and returns label -> formatted first
// value: a number (shortest form), the text of a non-numeric match, "" for no
// value, or "error: ..." when the query failed.
func values(t *testing.T, tile config.Tile, srcs map[string]source.Instant) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, b := range tile.Values {
		s, ok := srcs[b.Source]
		if !ok {
			t.Fatalf("binding %q: unknown source %q", b.Label, b.Source)
		}
		var res source.Result
		var err error
		if q, ok := s.(source.Querier); ok {
			res, err = q.Query(t.Context(), b.Query)
		} else {
			res.Samples, err = s.Instant(t.Context(), b.Query)
		}
		switch {
		case err != nil:
			out[b.Label] = "error: " + err.Error()
		case len(res.Samples) == 0:
			out[b.Label] = ""
		case res.Samples[0].Value != nil:
			out[b.Label] = strconv.FormatFloat(*res.Samples[0].Value, 'f', -1, 64)
		case len(res.Texts) > 0:
			out[b.Label] = res.Texts[0]
		default:
			out[b.Label] = ""
		}
	}
	return out
}

// fakeRoute describes the answer of one path of the fake server. Paths are
// matched against the request path without the query string.
type fakeRoute struct {
	Status     int               // 0 means 200
	File       string            // body file below testdata/
	WantQuery  string            // if set, the exact raw query string; 400 otherwise
	WantHeader map[string]string // 401 when a header is missing or different
}

// fake starts a test server for routes (keyed by request path). Unknown
// paths answer 404.
func fake(t *testing.T, routes map[string]fakeRoute) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rt, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		keys := make([]string, 0, len(rt.WantHeader))
		for k := range rt.WantHeader {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if r.Header.Get(k) != rt.WantHeader[k] {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		if rt.WantQuery != "" && r.URL.RawQuery != rt.WantQuery {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		data, err := os.ReadFile(filepath.Join("testdata", rt.File))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		st := rt.Status
		if st == 0 {
			st = http.StatusOK
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(st)
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv
}
