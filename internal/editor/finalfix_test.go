package editor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// taggedScript adds a script source whose "type" key carries a local tag: a
// generic decode into map[string]any does not see it, the loader does.
const taggedScript = `sources:
  vm: {type: prometheus, url: http://vm:8428}
  pwn:
    ? !x type
    : script
    command: probe.sh
    env:
      FOO: bar
`

func wantValidationError(t *testing.T, err error, what string) {
	t.Helper()
	var ve *ValidationError
	testutil.Require(t, errors.As(err, &ve), what, ": want ValidationError, got ", err)
}

// C1: a tagged key must not get a script source past the lock, neither by a
// raw write nor by restoring a history entry.
func TestScriptLockTaggedKey(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	_, v, _ := s.Read("sources.yaml")
	_, err := s.Write("sources.yaml", v, []byte(taggedScript))
	wantValidationError(t, err, "write")
	testutil.Eq(t, readFile(t, filepath.Join(dir, "sources.yaml")), validSources)

	// Restore: the entry is put into the history directly.
	must(t, s.addHistory("sources.yaml", []byte(taggedScript)))
	h, err := s.History("sources.yaml")
	must(t, err)
	testutil.Require(t, len(h) == 1, "history: ", h)
	_, err = s.Restore("sources.yaml", h[0].ID, v)
	wantValidationError(t, err, "restore")
	testutil.Eq(t, readFile(t, filepath.Join(dir, "sources.yaml")), validSources)
}

// C1: the lock compares what the loader sees. A config loaded from tagged
// content does hold the script source, and the comparison catches it even
// without the tag check.
func TestScriptLockComparesLoaderResult(t *testing.T) {
	s, _ := newTestStore(t, time.Second)
	dir := t.TempDir()
	for name, content := range map[string]string{"sources.yaml": taggedScript, "dashboard.yaml": validDashboard} {
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	cand, err := config.LoadWith(dir, s.r)
	must(t, err)
	testutil.Eq(t, cand.Sources["pwn"].Type, "script")
	testutil.Eq(t, s.checkScriptsUnchanged(cand), error(errScriptLocked))
}

// C1 (defence in depth): tags outside the YAML core schema are refused in
// every editable file; core tags stay allowed.
func TestNonCoreTagsRejected(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	bad := map[string][]string{
		"ezdash.yaml":    {"title: !x Home\n", "? !x title\n: Home\n", "title: !<tag:example.com,2000:x> Home\n"},
		"sources.yaml":   {taggedScript, "sources: !!omap\n  - vm: {type: prometheus, url: http://vm:8428}\n"},
		"dashboard.yaml": {strings.Replace(validDashboard, "title: L", "title: !foo L", 1)},
	}
	for name, contents := range bad {
		for _, c := range contents {
			cur, v, _ := s.Read(name)
			_, err := s.Write(name, v, []byte(c))
			var ve *ValidationError
			testutil.Require(t, errors.As(err, &ve), name, " ", c, ": want ValidationError, got ", err)
			testutil.Require(t, strings.Contains(ve.Msg, "tag"), ve.Msg)
			testutil.Eq(t, readFile(t, filepath.Join(dir, name)), string(cur))
		}
	}
	_, v, _ := s.Read("ezdash.yaml")
	_, err := s.Write("ezdash.yaml", v, []byte("title: !!str Home\ndefault_interval: !<tag:yaml.org,2002:str> 30s\n"))
	must(t, err)
}

const customTemplate = `ezdash_template: 1
params:
  target: { required: true }
tile:
  title: "{{target}}"
  widget: link
  href: "http://{{target}}"
`

// I1: validation sees the real widgets/ directory, so saves keep working
// once the dashboard uses a custom template, and a custom template that
// shadows a built-in is the one checked.
func TestValidateUsesCustomTemplates(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	must(t, os.MkdirAll(filepath.Join(dir, "widgets"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "widgets", "mine.yaml"), []byte(customTemplate), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "widgets", "netdata-host.yaml"), []byte(customTemplate), 0o644))
	dash := validDashboard +
		"          - id: c1\n            template: mine\n            params: {target: a}\n" +
		"          - id: c2\n            template: netdata-host\n            params: {target: b}\n"
	must(t, os.WriteFile(filepath.Join(dir, "dashboard.yaml"), []byte(dash), 0o644))
	_, err := config.LoadWith(dir, s.r)
	must(t, err) // the real config is valid

	_, v, _ := s.Read("ezdash.yaml")
	_, err = s.Write("ezdash.yaml", v, []byte("title: Changed\n"))
	must(t, err)
	_, v, _ = s.Read("dashboard.yaml")
	_, err = s.Write("dashboard.yaml", v, []byte(dash+"# edited\n"))
	must(t, err)

	// An unknown template is still refused.
	_, v, _ = s.Read("dashboard.yaml")
	_, err = s.Write("dashboard.yaml", v, []byte(strings.Replace(dash, "template: mine", "template: nope", 1)))
	wantValidationError(t, err, "unknown template")
}
