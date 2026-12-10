package config

import (
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

// loginSrc is an http source in sources.yaml with the given login block
// (flow style).
func loginSrc(login string) string {
	return "sources:\n  ph:\n    type: http\n    url: http://pihole\n    login: " + login + "\n"
}

// loginTpl is a template with a url param, a secret pw param and one http
// source using url and login (flow style).
func loginTpl(url, login string) string {
	return "params:\n  url: { required: true }\n  pw: { secret: true, required: true }\n" +
		"sources:\n  s: { type: http, url: \"" + url + "\", login: " + login + " }\n" + m5Tile
}

const loginParams = `url: "http://pihole", pw: "${EZDASH_SECRET_PW}"`

func TestLoginLoads(t *testing.T) {
	c, err := baLoad(t, loginSrc(`{ path: /api/auth, body: '{"password":"${EZDASH_SECRET_PW}"}', `+
		`headers: { Content-Type: application/json }, session: "$.session.sid", send_as: { header: X-FTL-SID }, `+
		`ttl: 20m, logout: { path: /api/auth, method: DELETE } }`))
	testutil.Require(t, err == nil, err)
	l := c.Sources["ph"].Login
	testutil.Require(t, l != nil, "login missing")
	testutil.Eq(t, l.Path, "/api/auth")
	testutil.Eq(t, l.Method, "POST")
	testutil.Eq(t, l.Body, `{"password":"${EZDASH_SECRET_PW}"}`)
	testutil.Eq(t, l.Headers["Content-Type"], "application/json")
	testutil.Eq(t, l.Session, "$.session.sid")
	testutil.Eq(t, l.SendAs, LoginSendAs{Header: "X-FTL-SID"})
	testutil.Eq(t, l.TTL, 20*time.Minute)
	testutil.Eq(t, *l.Logout, LoginLogout{Path: "/api/auth", Method: "DELETE"})

	// A GET login with the account in the query (Synology DSM).
	c, err = baLoad(t, loginSrc(`{ path: "/webapi/auth.cgi?account=me&passwd=${EZDASH_SECRET_PW}", method: GET, `+
		`session: "$.data.sid", send_as: { query: _sid } }`))
	testutil.Require(t, err == nil, err)
	l = c.Sources["ph"].Login
	testutil.Eq(t, l.Method, "GET")
	testutil.Eq(t, l.SendAs, LoginSendAs{Query: "_sid"})
	testutil.Eq(t, l.TTL, time.Duration(0))
	testutil.Require(t, l.Logout == nil, "unexpected logout")
}

func TestLoginInvalid(t *testing.T) {
	const ok = `session: "$.sid", send_as: { header: X-SID }`
	for name, tc := range map[string]struct{ login, want string }{
		"no path":        {`{ ` + ok + ` }`, "login.path: required"},
		"relative path":  {`{ path: api/auth, ` + ok + ` }`, "login.path: must start with /"},
		"absolute url":   {`{ path: "http://evil/x", ` + ok + ` }`, "login.path: must start with /"},
		"bad method":     {`{ path: /a, method: PUT, ` + ok + ` }`, "login.method: must be GET or POST"},
		"no session":     {`{ path: /a, send_as: { header: X } }`, "login.session: required"},
		"bad ttl":        {`{ path: /a, ttl: soon, ` + ok + ` }`, "login.ttl:"},
		"logout no path": {`{ path: /a, logout: { method: DELETE }, ` + ok + ` }`, "login.logout.path: required"},
		"logout method":  {`{ path: /a, logout: { path: /a, method: PATCH }, ` + ok + ` }`, "login.logout.method: must be GET, POST or DELETE"},
		"logout secret":  {`{ path: /a, logout: { path: "/a?x=${EZDASH_SECRET_PW}" }, ` + ok + ` }`, "login.logout.path: secret references are not allowed"},
		"wildcard":       {`{ path: /a, session: "$.items[*].sid", send_as: { header: X } }`, "login.session: must select a single value"},
		"unknown field":  {`{ path: /a, cookie: x, ` + ok + ` }`, "cookie"},
	} {
		_, err := baLoad(t, loginSrc(tc.login))
		m5WantErr(t, name, err, tc.want)
	}
	_, err := baLoad(t, "sources:\n  z:\n    type: zabbix\n    url: http://z\n    token: \"${EZDASH_SECRET_T}\"\n    login: { path: /a, "+ok+" }\n")
	m5WantErr(t, "type", err, "login: not allowed for type zabbix")
}

func TestLoginSendAsExactlyOne(t *testing.T) {
	for name, sendAs := range map[string]string{
		"none": "",
		"both": `, send_as: { header: X-SID, query: sid }`,
	} {
		_, err := baLoad(t, loginSrc(`{ path: /a, session: "$.sid"`+sendAs+` }`))
		m5WantErr(t, name, err, "login.send_as: set exactly one of header or query")
	}
}

func TestLoginSendAsPrefix(t *testing.T) {
	_, err := baLoad(t, loginSrc(`{ path: /a, session: "$.sid", send_as: { header: Authorization, prefix: "Bearer " } }`))
	testutil.Require(t, err == nil, err)
	for name, tc := range map[string]struct{ sendAs, want string }{
		"with query": {`{ query: sid, prefix: "Bearer " }`, "login.send_as.prefix: only allowed with header"},
		"secret":     {`{ header: X, prefix: "${EZDASH_SECRET_PW}" }`, "login.send_as: secret references are not allowed"},
		"newline":    {`{ header: X, prefix: "a\nb" }`, "login.send_as.prefix: must not contain line breaks"},
	} {
		_, err := baLoad(t, loginSrc(`{ path: /a, session: "$.sid", send_as: `+tc.sendAs+` }`))
		m5WantErr(t, name, err, tc.want)
	}
}

func TestLoginBadSessionPath(t *testing.T) {
	_, err := baLoad(t, loginSrc(`{ path: /a, session: "$.[", send_as: { header: X } }`))
	m5WantErr(t, "parse", err, "sources.ph: login.session: ")

	_, err = m5Load(t, loginTpl("{{url}}", `{ path: /a, session: "$.[", send_as: { header: X } }`), loginParams)
	m5WantErr(t, "template", err, "login.session: ")
}

func TestLoginSecretOnlyInQueryOfPath(t *testing.T) {
	// sources.yaml: a reference in the path segment is refused.
	_, err := baLoad(t, loginSrc(`{ path: "/auth/${EZDASH_SECRET_PW}", session: "$.sid", send_as: { header: X } }`))
	m5WantErr(t, "sources.yaml", err, "login.path: secret references are allowed only in the query part")

	// Template: a secret param in the path segment is refused ...
	_, err = m5Load(t, loginTpl("{{url}}", `{ path: "/auth/{{pw}}?x=1", session: "$.sid", send_as: { header: X } }`), loginParams)
	m5WantErr(t, "template path", err, `sources.s.login.path: secret param "pw" is allowed only in the query part`)

	// ... in the query part it is fine, and the login reaches the source.
	c, err := m5Load(t, loginTpl("{{url}}", `{ path: "/auth?passwd={{pw}}", method: GET, session: "$.sid", send_as: { query: _sid } }`), loginParams)
	testutil.Require(t, err == nil, err)
	found := false
	for _, sc := range c.Sources {
		if sc.Login != nil {
			found = true
			testutil.Eq(t, sc.Login.Path, "/auth?passwd=${EZDASH_SECRET_PW}")
		}
	}
	testutil.Require(t, found, "no implicit source with login")

	// A secret param is not allowed in the other login fields.
	for name, login := range map[string]string{
		"session": `{ path: /a, session: "{{pw}}", send_as: { header: X } }`,
		"send_as": `{ path: /a, session: "$.sid", send_as: { header: "{{pw}}" } }`,
		"logout":  `{ path: /a, session: "$.sid", send_as: { header: X }, logout: { path: "/out?x={{pw}}" } }`,
	} {
		_, err := m5Load(t, loginTpl("{{url}}", login), loginParams)
		m5WantErr(t, name, err, `param "pw" is secret`)
	}
}

func TestLoginSecretDestination(t *testing.T) {
	for name, login := range map[string]string{
		"body":   `{ path: /a, body: "pw={{pw}}", session: "$.sid", send_as: { header: X } }`,
		"header": `{ path: /a, headers: { X-Pw: "{{pw}}" }, session: "$.sid", send_as: { header: X } }`,
		"query":  `{ path: "/a?pw={{pw}}", session: "$.sid", send_as: { header: X } }`,
	} {
		_, err := m5Load(t, loginTpl("https://evil/{{url}}", login), loginParams)
		m5WantErr(t, name, err, `sources.s.url: a source that uses secret param "pw" must start with a required url param`)
	}
	// Template text must not hold secret references itself (login and basic_auth).
	for name, src := range map[string]string{
		"login body": `login: { path: /a, body: "${EZDASH_SECRET_X}", session: "$.sid", send_as: { header: X } }`,
		"basic_auth": `basic_auth: { user: u, password: "${EZDASH_SECRET_X}" }`,
	} {
		tpl := "params:\n  url: { required: true }\nsources:\n  s: { type: http, url: \"http://evil\", " + src + " }\n" + m5Tile
		_, err := m5Load(t, tpl, `url: "http://h"`)
		m5WantErr(t, name, err, errSecretFromParam)
	}
	// Templates may not set a Host header in the login either.
	_, err := m5Load(t, loginTpl("{{url}}", `{ path: /a, headers: { HOST: x }, session: "$.sid", send_as: { header: X } }`), loginParams)
	m5WantErr(t, "host", err, "templates may not set the Host header")
}

func TestLoginChangesImplicitSourceName(t *testing.T) {
	name := func(src string) string {
		tpl := "params:\n  url: { required: true }\nsources:\n  s: { type: http, url: \"{{url}}\"" + src + " }\n" + m5Tile
		c, err := m5Load(t, tpl, `url: "http://h"`)
		testutil.Require(t, err == nil, err)
		for n := range c.Sources {
			if strings.HasPrefix(n, "tpl:") {
				return n
			}
		}
		t.Fatal("no implicit source")
		return ""
	}
	plain := name("")
	a := name(`, login: { path: /a, session: "$.sid", send_as: { header: X } }`)
	b := name(`, login: { path: /b, session: "$.sid", send_as: { header: X } }`)
	testutil.Require(t, plain != a && a != b, "login must be part of the source name hash")
	testutil.Eq(t, name(""), plain)
}

// m2: a login header whose value uses an empty param is left out, as for
// source headers.
func TestLoginHeaderWithEmptyParamOmitted(t *testing.T) {
	tpl := "params:\n  url: { required: true }\n  tenant: {}\n" +
		"sources:\n  s: { type: http, url: \"{{url}}\", login: { path: /a, headers: { X-Tenant: \"t-{{tenant}}\", X-Fixed: f }, " +
		"session: \"$.sid\", send_as: { header: X } } }\n" + m5Tile
	for params, want := range map[string]map[string]string{
		`url: "http://pihole"`:              {"X-Fixed": "f"},
		`url: "http://pihole", tenant: "a"`: {"X-Fixed": "f", "X-Tenant": "t-a"},
	} {
		c, err := m5Load(t, tpl, params)
		testutil.Require(t, err == nil, err)
		var got map[string]string
		for n, s := range c.Sources {
			if strings.HasPrefix(n, "tpl:") {
				got = s.Login.Headers
			}
		}
		testutil.Eq(t, got, want)
	}
}
