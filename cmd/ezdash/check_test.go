package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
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
	testutil.Eq(t, out, "ok: 1 pages, 39 tiles, 14 sources\n")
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

const probeSecretVar = "EZDASH_SECRET_CHECKTEST_PW"

// probeCfg is a config with tile f (fake template at svc), a link tile
// (nothing to probe) and an unused plain source.
func probeCfg(t *testing.T, svc *testutil.FakeService) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "widgets"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "widgets/fake.yaml", testutil.FakeTemplate)
	writeFile(t, dir, "sources.yaml", "sources:\n  raw:\n    type: http\n    url: "+svc.URL+"\n")
	writeFile(t, dir, "dashboard.yaml", "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
		"          - id: f\n            template: fake\n            params: { url: \""+svc.URL+"\", pw: \"${"+probeSecretVar+"}\" }\n"+
		"          - id: l\n            title: L\n            widget: link\n            href: https://home.example\n")
	return dir
}

var durationRe = regexp.MustCompile(`\b\d+ms\b`)

func TestCheckProbeOutput(t *testing.T) {
	svc := testutil.NewFakeService(t, "pr0be-pw")
	dir := probeCfg(t, svc)

	t.Setenv(probeSecretVar, "pr0be-pw")
	code, out, errOut := runCheck("-probe", "-config", dir)
	testutil.Eq(t, errOut, "")
	testutil.Eq(t, durationRe.ReplaceAllString(out, "Nms"), "ok: 1 pages, 2 tiles, 2 sources\n"+
		"tile f (fake)\n"+
		"  login POST /api/auth 200 Nms\n"+
		"  request GET /api/x 200 Nms\n"+
		"  value V = 42\n")
	testutil.Eq(t, code, 0)
	testutil.Eq(t, svc.Logouts.Load(), int32(1))

	// Forbidden: the request fails with a hint, exit code 1.
	svc.Answer(403, "application/json", `{}`)
	code, out, _ = runCheck("-probe", "-config", dir)
	testutil.Eq(t, durationRe.ReplaceAllString(out, "Nms"), "ok: 1 pages, 2 tiles, 2 sources\n"+
		"tile f (fake)\n"+
		"  login POST /api/auth 200 Nms\n"+
		"  request GET /api/x 403 Nms forbidden: HTTP 403: token lacks permission\n"+
		"  hint: The token lacks a permission; see the integration's required permissions.\n"+
		"  value V forbidden: HTTP 403: token lacks permission\n")
	testutil.Eq(t, code, 1)

	// A service cannot inject terminal escapes.
	svc.Answer(200, "application/json", `{"v": "a\u001b[2Jb\u009bc"}`)
	code, out, _ = runCheck("-probe", "-config", dir)
	testutil.Eq(t, code, 0)
	testutil.Require(t, strings.Contains(out, "  value V = a\uFFFD[2Jb\uFFFDc\n"), out)
	testutil.Require(t, !strings.ContainsAny(out, "\x1b\u009b"), out)

	// Wrong password: login 401, exit code 1, the secret is never printed.
	t.Setenv(probeSecretVar, "wrong-pw-value")
	code, out, errOut = runCheck("-probe", "-config", dir)
	testutil.Eq(t, durationRe.ReplaceAllString(out, "Nms"), "ok: 1 pages, 2 tiles, 2 sources\n"+
		"tile f (fake)\n"+
		"  login POST /api/auth 401 Nms login: login failed: HTTP 401\n"+
		"  hint: Check the credentials (user and password, or the OAuth2 client and token endpoint); the login path may differ in this service version.\n"+
		"  value V login: login failed: HTTP 401\n")
	testutil.Eq(t, code, 1)
	testutil.Require(t, !strings.Contains(out+errOut, "wrong-pw-value"), "secret printed")

	// A probe needs the real secrets.
	code, _, errOut = runCheck("-probe", "-allow-missing-secrets", "-config", dir)
	testutil.Eq(t, code, 2)
	testutil.Require(t, strings.Contains(errOut, "-probe"), errOut)
}
