package secrets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

type mapEnv map[string]string

func (m mapEnv) Lookup(k string) (string, bool) { v, ok := m[k]; return v, ok }

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	testutil.Require(t, os.WriteFile(path, []byte(content), 0o600) == nil, "write ", path)
}

func newResolver(t *testing.T) Resolver {
	t.Helper()
	return Resolver{Env: mapEnv{"EZDASH_SECRET_TOKEN": "abc"}.Lookup, Dir: t.TempDir()}
}

func TestExpand(t *testing.T) {
	r := newResolver(t)
	writeFile(t, filepath.Join(r.Dir, "zbx"), "s3cret\n")
	got, err := r.Expand("Bearer ${EZDASH_SECRET_TOKEN}")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, got, "Bearer abc")
	got, err = r.Expand("${file:" + r.Dir + "/zbx}")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, got, "s3cret")
	got, err = r.Expand("plain")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, got, "plain")
}

func TestExpandMissing(t *testing.T) {
	r := newResolver(t)
	for _, s := range []string{"${EZDASH_SECRET_NOPE}", "${file:" + r.Dir + "/nope}"} {
		_, err := r.Expand(s)
		testutil.Require(t, err != nil, s)
		testutil.Require(t, strings.Contains(err.Error(), s), err)
	}
}

func TestCheckAccepts(t *testing.T) {
	r := newResolver(t)
	for _, s := range []string{"plain", "${EZDASH_SECRET_X}", "a ${EZDASH_SECRET_A_1} b", "${file:" + r.Dir + "/zbx}"} {
		testutil.Require(t, r.Check(s) == nil, s)
	}
}

func TestCheckRejects(t *testing.T) {
	r := newResolver(t)
	for _, s := range []string{"${HOME}", "${file:/etc/passwd}", "${file:" + r.Dir + "/../x}",
		"${EZDASH_SECRET_}", "${unclosed", "${file:}", "${file:" + r.Dir + "}"} {
		err := r.Check(s)
		testutil.Require(t, err != nil, s)
		testutil.Require(t, !strings.Contains(err.Error(), "abc"), "leak")
	}
}

func TestRedact(t *testing.T) {
	testutil.Eq(t, Redact(`Get "https://u:pw@vm:8428/api": dial tcp`), `Get "https://***@vm:8428/api": dial tcp`)
	testutil.Eq(t, Redact("header X-API-Key=abc failed", "abc"), "header X-API-Key=*** failed")
	testutil.Eq(t, Redact("nothing", ""), "nothing")
}

func TestFromEnv(t *testing.T) {
	t.Setenv("EZDASH_SECRETS_DIR", "")
	testutil.Eq(t, FromEnv().Dir, "/secrets")
	t.Setenv("EZDASH_SECRETS_DIR", "/x/y")
	testutil.Eq(t, FromEnv().Dir, "/x/y")
}
