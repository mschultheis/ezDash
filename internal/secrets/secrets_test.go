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

func TestNoEchoOfRawInput(t *testing.T) {
	r := newResolver(t)
	for _, s := range []string{"http://u:pa${ss@host/", "http://u:p${ss}@h/", "${pa ss}", "${pa-ss:x}"} {
		for _, err := range []error{r.Check(s), func() error { _, e := r.Expand(s); return e }()} {
			testutil.Require(t, err != nil, s)
			for _, leak := range []string{"ss@host", "pa", "ss}", "-ss"} {
				testutil.Require(t, !strings.Contains(err.Error(), leak), s, " leaked ", leak, ": ", err)
			}
		}
	}
}

func TestExpandErrorsDoNotLeakValues(t *testing.T) {
	r := newResolver(t)
	_, err := r.Expand("${EZDASH_SECRET_TOKEN} ${HOME}")
	testutil.Require(t, err != nil, "disallowed ref must fail")
	testutil.Require(t, !strings.Contains(err.Error(), "abc"), "leak: ", err)
	testutil.Require(t, !strings.Contains(err.Error(), "HOME"), err)
}

func TestExpandMultipleAndNoReexpand(t *testing.T) {
	r := Resolver{Env: mapEnv{"EZDASH_SECRET_A": "1", "EZDASH_SECRET_B": "${EZDASH_SECRET_A}"}.Lookup, Dir: t.TempDir()}
	got, err := r.Expand("${EZDASH_SECRET_A}-${EZDASH_SECRET_A}")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, got, "1-1")
	got, err = r.Expand("${EZDASH_SECRET_B}")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, got, "${EZDASH_SECRET_A}")
}

func TestExpandNilEnv(t *testing.T) {
	_, err := Resolver{Dir: "/x"}.Expand("${EZDASH_SECRET_A}")
	testutil.Require(t, err != nil, "expected error, not panic")
}

func TestRedactHardening(t *testing.T) {
	testutil.Eq(t, Redact("https://u:p@ss@h/x"), "https://***@h/x")
	testutil.Eq(t, Redact("https://tok@h"), "https://***@h")
	testutil.Eq(t, Redact("https://h/a@b"), "https://h/a@b")
	testutil.Eq(t, Redact("x abcdef y", "abc", "abcdef"), "x *** y")
	testutil.Eq(t, Redact("x abc y", "", "abc"), "x *** y")
}
