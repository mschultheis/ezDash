package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/schema"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
	"golang.org/x/crypto/bcrypt"
)

func TestHashPasswordCmd(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runSubcommand([]string{"hash-password"}, strings.NewReader("secret\n"), &out, &errOut)
	testutil.Eq(t, code, 0)
	h := strings.TrimSuffix(out.String(), "\n")
	testutil.Require(t, strings.HasPrefix(h, "$2a$12$"), "got ", h)
	testutil.Require(t, !strings.Contains(h, "\n"), "extra output: ", out.String())
	testutil.Require(t, bcrypt.CompareHashAndPassword([]byte(h), []byte("secret")) == nil, "hash does not match")
	testutil.Eq(t, errOut.String(), "")
}

func TestHashPasswordCmdRejects(t *testing.T) {
	for _, in := range []string{"", "\n", "\r\n", strings.Repeat("x", 73) + "\n"} {
		var out, errOut bytes.Buffer
		code := runSubcommand([]string{"hash-password"}, strings.NewReader(in), &out, &errOut)
		testutil.Eq(t, code, 1)
		testutil.Eq(t, out.String(), "")
		testutil.Require(t, errOut.Len() > 0, "no error message")
		testutil.Require(t, !strings.Contains(errOut.String(), "xxx"), "password echoed")
	}
}

func TestSubcommandUsage(t *testing.T) {
	for _, args := range [][]string{{"bogus"}, {"hash-password", "extra"}} {
		var out, errOut bytes.Buffer
		testutil.Eq(t, runSubcommand(args, strings.NewReader(""), &out, &errOut), 2)
		testutil.Require(t, strings.Contains(errOut.String(), "usage"), errOut.String())
	}
}

func TestVersionSubcommand(t *testing.T) {
	var out, errOut bytes.Buffer
	testutil.Eq(t, runSubcommand([]string{"version"}, strings.NewReader(""), &out, &errOut), 0)
	testutil.Require(t, strings.HasPrefix(out.String(), "ezdash "), out.String())
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAuthSettings(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "ezdash.yaml", "title: Lab\nauth:\n  login:\n    password_hash: \"${EZDASH_SECRET_H}\"\n")
	writeFile(t, dir, "sources.yaml", "sources: {}\n")
	writeFile(t, dir, "dashboard.yaml", "pages: [\n") // broken: degraded

	store := config.OpenStore(dir)
	c, err := store.Current()
	testutil.Require(t, c == nil && err != nil, "store not degraded")

	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: dir}
	settings := authSettings(store, dir, r, func() time.Time { return now })

	a, err := settings()
	testutil.Require(t, err == nil, err)
	testutil.Require(t, a.Login != nil && a.Login.Username == "admin", "login not loaded: ", a)

	// Cached for up to 2 s.
	writeFile(t, dir, "ezdash.yaml", "title: Lab\n")
	a, _ = settings()
	testutil.Require(t, a.Login != nil, "cache not used")
	now = now.Add(2*time.Second + time.Millisecond)
	a, err = settings()
	testutil.Require(t, err == nil, err)
	testutil.Require(t, a.Login == nil, "cache not expired")

	// Broken ezdash.yaml: error (callers fail closed).
	writeFile(t, dir, "ezdash.yaml", "auth: [\n")
	now = now.Add(3 * time.Second)
	_, err = settings()
	testutil.Require(t, err != nil, "no error for broken ezdash.yaml")

	// A valid store config wins.
	ok := config.AuthConfig{PublicView: true}
	cfgStore := fakeCurrent{c: &config.Config{Settings: config.Settings{Auth: ok}}}
	a, err = authSettings(cfgStore, dir, r, func() time.Time { return now })()
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, a.PublicView, true)
}

type fakeCurrent struct{ c *config.Config }

func (f fakeCurrent) Current() (*config.Config, error) { return f.c, nil }

func TestSchemaSubcommand(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	var out, errOut bytes.Buffer
	testutil.Eq(t, runSubcommand([]string{"schema", "-out", dir}, strings.NewReader(""), &out, &errOut), 0)
	for _, n := range []string{"ezdash", "sources", "dashboard", "template"} {
		want, _ := schema.FileJSON(n)
		got, err := os.ReadFile(filepath.Join(dir, n+".schema.json"))
		if err != nil {
			t.Fatal(err)
		}
		testutil.Eq(t, string(got), string(want))
	}
	testutil.Eq(t, runSubcommand([]string{"schema"}, strings.NewReader(""), &out, &errOut), 2)
}
