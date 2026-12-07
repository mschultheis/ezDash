package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func testResolver(t *testing.T) secrets.Resolver {
	return secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: t.TempDir()}
}

func abs(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		panic(err)
	}
	return a
}

func TestLoadM2Valid(t *testing.T) {
	c, err := LoadWith("testdata/m2-valid", testResolver(t))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Settings.History, History{Retention: 72 * time.Hour, Raw: 12 * time.Hour, Resolution: 5 * time.Minute})
	h := c.Sources["api"]
	testutil.Eq(t, h.Type, "http")
	testutil.Eq(t, h.HTTP.Method, "GET")
	s := c.Sources["backup"]
	testutil.Eq(t, s.Script.Command, "backup/age.sh")
	testutil.Eq(t, s.Script.Dir, filepath.Join(abs("testdata/m2-valid"), "scripts"))
	testutil.Eq(t, s.Script.Args, []string{"--repo", "nas"})
	testutil.Eq(t, s.Script.Env["TOKEN"], "${EZDASH_SECRET_API}")
	testutil.Eq(t, s.Timeout, 10*time.Second)
	testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].Widget, "list")
}

func TestHistoryDefaults(t *testing.T) {
	c, err := Load("testdata/valid")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Settings.History, History{Retention: 168 * time.Hour, Raw: 24 * time.Hour, Resolution: 5 * time.Minute})
}

func TestHistoryDisabled(t *testing.T) {
	var s Settings
	f := false
	testutil.Require(t, loadHistory(rawHistory{Enabled: &f}, &s) == nil, "load")
	testutil.Eq(t, s.History.Disabled, true)
}

func TestParseLongDuration(t *testing.T) {
	for in, want := range map[string]time.Duration{"7d": 168 * time.Hour, "36h": 36 * time.Hour, "90d": 90 * 24 * time.Hour} {
		got, err := ParseLongDuration(in)
		testutil.Require(t, err == nil, in, ": ", err)
		testutil.Eq(t, got, want)
	}
	for _, bad := range []string{"1.5d", "0d", "d", "-1d", "", "0s", "106752d", "36501d", "9223372036854775807d"} {
		_, err := ParseLongDuration(bad)
		testutil.Require(t, err != nil, "expected error for ", bad)
	}
}

func TestLoadHistoryBounds(t *testing.T) {
	cases := map[string]rawHistory{
		"resolution must not exceed raw":        {Retention: "30d", Raw: "1h", Resolution: "2h"},
		"resolution: at most 24h":               {Retention: "90d", Raw: "90d", Resolution: "365d"},
		"history: resolution: invalid duration": {Resolution: "106752d"},
	}
	for want, r := range cases {
		var s Settings
		err := loadHistory(r, &s)
		testutil.Require(t, err != nil, want, ": expected error")
		testutil.Require(t, strings.Contains(err.Error(), want), "got ", err.Error(), " want ", want)
	}
	var s Settings
	testutil.Require(t, loadHistory(rawHistory{Retention: "30d", Raw: "2d", Resolution: "24h"}, &s) == nil, "24h ok")
}

func TestLoadM2Rejects(t *testing.T) {
	cases := map[string]string{
		"m2-script-dotdot":    `sources.yaml: sources.backup: command: must stay inside the scripts directory`,
		"m2-script-abs":       `sources.yaml: sources.backup: command: must stay inside the scripts directory`,
		"m2-script-url":       `sources.yaml: sources.backup: url is not allowed for type script`,
		"m2-script-env-path":  `sources.yaml: sources.backup: env.PATH: reserved`,
		"m2-script-env-ref":   `sources.yaml: sources.backup: env.TOKEN: secret reference ${...} not allowed`,
		"m2-script-timeout":   `sources.yaml: sources.backup: timeout: at most 60s`,
		"m2-http-no-url":      `sources.yaml: sources.api: url is required`,
		"m2-http-method":      `sources.yaml: sources.api: method: must be GET or POST`,
		"m2-prom-command":     `sources.yaml: sources.vm: command is not allowed for type prometheus`,
		"m2-list-empty":       `dashboard.yaml: pages[0].groups[0].tiles[0]: list widget requires values`,
		"m2-list-too-many":    `list widget allows at most 20 values, got 21`,
		"m2-history-bad":      `ezdash.yaml: history: raw must not exceed retention`,
		"m2-history-too-long": `ezdash.yaml: history: retention: at most 90d`,
	}
	for dir, want := range cases {
		_, err := LoadWith("testdata/"+dir, testResolver(t))
		testutil.Require(t, err != nil, dir, ": expected error")
		testutil.Require(t, strings.Contains(err.Error(), want), dir, ": got ", err.Error(), " want ", want)
	}
}

// Env names that make an interpreter or the dynamic loader run other code
// are reserved, like PATH.
func TestScriptEnvReservedInterpreterHooks(t *testing.T) {
	dash, err := os.ReadFile("testdata/m2-script-env-path/dashboard.yaml")
	testutil.Require(t, err == nil, err)
	for _, k := range []string{"BASH_ENV", "ENV", "LD_PRELOAD", "LD_LIBRARY_PATH", "LD_AUDIT", "DYLD_INSERT_LIBRARIES",
		"PYTHONSTARTUP", "PYTHONPATH", "PERL5OPT", "NODE_OPTIONS", "RUBYOPT"} {
		dir := t.TempDir()
		testutil.Require(t, os.WriteFile(filepath.Join(dir, "dashboard.yaml"), dash, 0o600) == nil)
		src := "sources:\n  backup:\n    type: script\n    command: a.sh\n    env:\n      " + k + ": /x\n"
		testutil.Require(t, os.WriteFile(filepath.Join(dir, "sources.yaml"), []byte(src), 0o600) == nil)
		_, err := LoadWith(dir, testResolver(t))
		testutil.Require(t, err != nil && strings.Contains(err.Error(), "env."+k+": reserved"), k, ": got ", err)
	}
	// Ordinary names stay allowed.
	dir := t.TempDir()
	testutil.Require(t, os.WriteFile(filepath.Join(dir, "dashboard.yaml"), dash, 0o600) == nil)
	src := "sources:\n  backup:\n    type: script\n    command: a.sh\n    env: {MODE: fast, LEVEL: \"2\"}\n"
	testutil.Require(t, os.WriteFile(filepath.Join(dir, "sources.yaml"), []byte(src), 0o600) == nil)
	_, err = LoadWith(dir, testResolver(t))
	testutil.Require(t, err == nil, err)
}
