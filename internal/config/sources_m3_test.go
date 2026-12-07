package config

import (
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func testResolver(t *testing.T) secrets.Resolver {
	t.Helper()
	return secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: t.TempDir()}
}

func TestLoadZabbixNetdataSources(t *testing.T) {
	c, err := LoadWith("testdata/zabbix-netdata", testResolver(t))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Sources["zbx"].Type, "zabbix")
	testutil.Eq(t, c.Sources["zbx"].Token, "${EZDASH_SECRET_ZBX}") // unexpanded
	testutil.Eq(t, c.Sources["nd"].Type, "netdata")
}

func TestTokenMustBeReference(t *testing.T) {
	_, err := LoadWith("testdata/token-plaintext", testResolver(t))
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "sources.zbx: token: only a secret reference"), err)
	testutil.Require(t, !strings.Contains(err.Error(), "abc123"), "leak")
}

func TestTokenRejectsForeignEnv(t *testing.T) {
	_, err := LoadWith("testdata/token-foreign-env", testResolver(t))
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "sources.zbx: token: only a secret reference"), err)
}

func TestCheckToken(t *testing.T) {
	r := testResolver(t)
	testutil.Require(t, checkToken("", r) == nil, "empty")
	testutil.Require(t, checkToken("${EZDASH_SECRET_A}", r) == nil, "ref")
	testutil.Require(t, checkToken("${file:"+r.Dir+"/tok}", r) == nil, "file ref")
	for _, bad := range []string{"x${EZDASH_SECRET_A}", "${EZDASH_SECRET_A}x", "${EZDASH_SECRET_A}${EZDASH_SECRET_B}", "${HOME}", "plain"} {
		err := checkToken(bad, r)
		testutil.Require(t, err != nil, bad)
		testutil.Require(t, !strings.Contains(err.Error(), "plain"), "leak")
	}
}
