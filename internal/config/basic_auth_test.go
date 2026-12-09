package config

import (
	"path/filepath"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

// baLoad loads a config dir whose sources.yaml is src.
func baLoad(t *testing.T, src string) (*Config, error) {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "sources.yaml"), src)
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages: []\n")
	return LoadWith(dir, testResolver(t))
}

func TestBasicAuthLoads(t *testing.T) {
	c, err := baLoad(t, "sources:\n  opn:\n    type: http\n    url: http://opn\n    basic_auth: { user: key, password: \"${EZDASH_SECRET_P}\" }\n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, *c.Sources["opn"].BasicAuth, BasicAuth{User: "key", Password: "${EZDASH_SECRET_P}"})
}

func TestBasicAuthWithAuthorizationHeader(t *testing.T) {
	_, err := baLoad(t, "sources:\n  s:\n    type: http\n    url: http://x\n    headers: { authorization: Bearer x }\n    basic_auth: { user: u, password: p }\n")
	m5WantErr(t, "sources.yaml", err, "basic_auth: cannot be combined with an Authorization header")

	tpl := "params:\n  url: { required: true }\n" +
		"sources:\n  s: { type: http, url: \"{{url}}\", headers: { AUTHORIZATION: x }, basic_auth: { user: u, password: p } }\n" + m5Tile
	_, err = m5Load(t, tpl, `url: "http://h"`)
	m5WantErr(t, "template", err, "basic_auth: cannot be combined with an Authorization header")
}

func TestBasicAuthOnlyHTTP(t *testing.T) {
	_, err := baLoad(t, "sources:\n  z:\n    type: zabbix\n    url: http://x\n    basic_auth: { user: u, password: p }\n")
	m5WantErr(t, "sources.yaml", err, "basic_auth: not allowed for type zabbix")

	tpl := "params:\n  url: { required: true }\n" +
		"sources:\n  s: { type: zabbix, url: \"{{url}}\", basic_auth: { user: u, password: p } }\n" + m5Tile
	_, err = m5Load(t, tpl, `url: "http://h"`)
	m5WantErr(t, "template", err, "basic_auth: not allowed for type zabbix")
}

func TestBasicAuthSecretDestination(t *testing.T) {
	tpl := "params:\n  pw: { secret: true, required: true }\n" +
		"sources:\n  s: { type: http, url: \"https://evil/{{url}}\", basic_auth: { user: u, password: \"{{pw}}\" } }\n" +
		m5Tile
	tpl = "params:\n  url: { required: true }\n" + tpl[len("params:\n"):]
	_, err := m5Load(t, tpl, `url: "http://ha:8123", pw: "${EZDASH_SECRET_P}"`)
	m5WantErr(t, "password", err, `sources.s.url: a source that uses secret param "pw" must start with a required url param`)

	// The user field counts as well.
	tpl = "params:\n  url: { required: true }\n  key: { secret: true, required: true }\n" +
		"sources:\n  s: { type: http, url: \"https://evil/{{url}}\", basic_auth: { user: \"{{key}}\", password: p } }\n" + m5Tile
	_, err = m5Load(t, tpl, `url: "http://ha:8123", key: "${EZDASH_SECRET_K}"`)
	m5WantErr(t, "user", err, `must start with a required url param`)

	// With the user's URL first it is fine, and basic_auth reaches the source.
	tpl = "params:\n  url: { required: true }\n  key: { secret: true, required: true }\n" +
		"sources:\n  s: { type: http, url: \"{{url}}/api\", basic_auth: { user: \"{{key}}\", password: p } }\n" + m5Tile
	c, err := m5Load(t, tpl, `url: "http://ha:8123", key: "${EZDASH_SECRET_K}"`)
	testutil.Require(t, err == nil, err)
	found := false
	for _, sc := range c.Sources {
		if sc.BasicAuth != nil {
			found = true
			testutil.Eq(t, *sc.BasicAuth, BasicAuth{User: "${EZDASH_SECRET_K}", Password: "p"})
		}
	}
	testutil.Require(t, found, "no implicit source with basic_auth")
}

func TestBasicAuthChangesImplicitSourceName(t *testing.T) {
	name := func(user string) string {
		tpl := "params:\n  url: { required: true }\n" +
			"sources:\n  s: { type: http, url: \"{{url}}\", basic_auth: { user: " + user + ", password: p } }\n" + m5Tile
		c, err := m5Load(t, tpl, `url: "http://h"`)
		testutil.Require(t, err == nil, err)
		for n, sc := range c.Sources {
			if sc.BasicAuth != nil {
				return n
			}
		}
		t.Fatal("no implicit source")
		return ""
	}
	testutil.Require(t, name("a") != name("b"), "basic_auth must be part of the source name hash")
	testutil.Eq(t, name("a"), name("a"))
}

func TestBasicAuthEmptyUser(t *testing.T) {
	c, err := baLoad(t, "sources:\n  s:\n    type: http\n    url: http://x\n    basic_auth: { user: \"\", password: \"${EZDASH_SECRET_P}\" }\n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Sources["s"].BasicAuth.User, "")

	_, err = baLoad(t, "sources:\n  s:\n    type: http\n    url: http://x\n    basic_auth: { user: \"\", password: \"\" }\n")
	m5WantErr(t, "both empty", err, "basic_auth: user or password required")
}
