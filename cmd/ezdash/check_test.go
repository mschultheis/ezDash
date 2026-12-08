package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

const checkSecretVar = "EZDASH_SECRET_CHECKTEST_TOKEN"

// unsetEnv removes name for the test and restores it afterwards.
func unsetEnv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	os.Unsetenv(name)
}

func checkCfg(t *testing.T, dashboard string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "sources.yaml", "sources:\n  api:\n    type: http\n    url: http://127.0.0.1:1\n    headers:\n      Authorization: \"Bearer ${"+checkSecretVar+"}\"\n")
	writeFile(t, dir, "dashboard.yaml", dashboard)
	return dir
}

const okDashboard = "pages:\n  - name: Home\n    groups:\n      - name: G\n        tiles:\n          - title: A\n            widget: stat\n            values:\n              - { source: api, query: '/x $.v' }\n          - title: B\n            widget: link\n            href: https://example.com\n"

func runCheck(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runSubcommand(append([]string{"check"}, args...), strings.NewReader(""), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestCheckSubcommandHomelab(t *testing.T) {
	code, out, errOut := runCheck("-allow-missing-secrets", "-config", filepath.Join("..", "..", "examples", "homelab"))
	testutil.Eq(t, code, 0)
	testutil.Eq(t, out, "ok: 1 pages, 35 tiles, 10 sources\n")
	testutil.Eq(t, errOut, "")
}

func TestCheckSubcommandBrokenCopy(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"ezdash.yaml", "sources.yaml", "dashboard.yaml"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "examples", "homelab", n))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, n, string(b))
	}
	writeFile(t, dir, "dashboard.yaml", "pages: [\n")
	code, out, errOut := runCheck("-allow-missing-secrets", "-config", dir)
	testutil.Eq(t, code, 1)
	testutil.Eq(t, out, "")
	testutil.Require(t, strings.Contains(errOut, "dashboard.yaml"), errOut)
}

func TestCheckSubcommandSecrets(t *testing.T) {
	dir := checkCfg(t, okDashboard)

	unsetEnv(t, checkSecretVar)
	code, out, errOut := runCheck("-config", dir)
	testutil.Eq(t, code, 1)
	testutil.Eq(t, out, "")
	testutil.Require(t, strings.Contains(errOut, checkSecretVar) && strings.Contains(errOut, "not set"), errOut)

	code, out, errOut = runCheck("-allow-missing-secrets", "-config", dir)
	testutil.Eq(t, code, 0)
	testutil.Eq(t, out, "ok: 1 pages, 2 tiles, 1 sources\n")
	testutil.Eq(t, errOut, "")

	t.Setenv(checkSecretVar, "s3cr3t-value")
	code, out, errOut = runCheck("-config", dir)
	testutil.Eq(t, code, 0)
	testutil.Eq(t, out, "ok: 1 pages, 2 tiles, 1 sources\n")
	testutil.Require(t, !strings.Contains(out+errOut, "s3cr3t"), "secret printed")
}

func TestCheckSubcommandConfigDirFromEnv(t *testing.T) {
	dir := checkCfg(t, okDashboard)
	t.Setenv(checkSecretVar, "x")
	t.Setenv("EZDASH_CONFIG_DIR", dir)
	code, out, _ := runCheck()
	testutil.Eq(t, code, 0)
	testutil.Eq(t, out, "ok: 1 pages, 2 tiles, 1 sources\n")
}

func TestCheckSubcommandLoadErrorHidesSecret(t *testing.T) {
	dir := checkCfg(t, "pages:\n  - name: Home\n    groups:\n      - name: G\n        tiles:\n          - title: A\n            widget: nope\n")
	t.Setenv(checkSecretVar, "s3cr3t-value")
	code, out, errOut := runCheck("-config", dir)
	testutil.Eq(t, code, 1)
	testutil.Eq(t, out, "")
	testutil.Require(t, strings.Contains(errOut, "unknown widget"), errOut)
	testutil.Require(t, !strings.Contains(errOut, "s3cr3t"), "secret printed")
}

func TestCheckSubcommandUsage(t *testing.T) {
	code, _, errOut := runCheck("extra")
	testutil.Eq(t, code, 2)
	testutil.Require(t, strings.Contains(errOut, "usage"), errOut)
}

func TestCheckSubcommandUnterminatedRef(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "sources.yaml", "sources:\n  api:\n    type: http\n    url: http://127.0.0.1:1\n    headers:\n      Authorization: \"Bearer ${EZDASH_SECRET_X\"\n")
	writeFile(t, dir, "dashboard.yaml", "pages: []\n")
	code, out, errOut := runCheck("-allow-missing-secrets", "-config", dir)
	testutil.Eq(t, code, 1)
	testutil.Eq(t, out, "")
	testutil.Require(t, strings.Contains(errOut, "unterminated"), errOut)
}

func TestCheckSubcommandMissingSecretFile(t *testing.T) {
	secretsDir := t.TempDir()
	t.Setenv("EZDASH_SECRETS_DIR", secretsDir)
	dir := t.TempDir()
	writeFile(t, dir, "sources.yaml", "sources:\n  api:\n    type: http\n    url: http://127.0.0.1:1\n    headers:\n      Authorization: \"Bearer ${file:"+filepath.Join(secretsDir, "missing")+"}\"\n")
	writeFile(t, dir, "dashboard.yaml", "pages: []\n")
	code, out, errOut := runCheck("-allow-missing-secrets", "-config", dir)
	testutil.Eq(t, code, 1)
	testutil.Eq(t, out, "")
	testutil.Require(t, strings.Contains(errOut, "file not readable"), errOut)
}

func TestCheckSubcommandThemes(t *testing.T) {
	t.Setenv(checkSecretVar, "x")
	// An unknown theme fails with the setting and the name.
	dir := checkCfg(t, okDashboard)
	writeFile(t, dir, "ezdash.yaml", "theme: nope\n")
	code, out, errOut := runCheck("-config", dir)
	testutil.Eq(t, code, 1)
	testutil.Eq(t, out, "")
	testutil.Require(t, strings.Contains(errOut, "ezdash.yaml: theme: ") && strings.Contains(errOut, `"nope"`), errOut)

	// A broken theme file for the light side fails too.
	dir = checkCfg(t, okDashboard)
	writeFile(t, dir, "ezdash.yaml", "theme:\n  dark: graphite\n  light: daylight\n")
	testutil.Require(t, os.MkdirAll(filepath.Join(dir, "themes"), 0o755) == nil)
	writeFile(t, dir, filepath.Join("themes", "daylight.yaml"), "name: daylight\n")
	code, _, errOut = runCheck("-config", dir)
	testutil.Eq(t, code, 1)
	testutil.Require(t, strings.Contains(errOut, "theme.light") && strings.Contains(errOut, "ezdash_theme"), errOut)

	// Built-in and valid user themes pass.
	dir = checkCfg(t, okDashboard)
	writeFile(t, dir, "ezdash.yaml", "theme:\n  dark: graphite\n  light: daylight\n")
	code, _, errOut = runCheck("-config", dir)
	testutil.Eq(t, code, 0)
	testutil.Eq(t, errOut, "")
}
