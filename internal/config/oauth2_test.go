package config

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// oaLoad loads a config dir whose sources.yaml has one source "s" of type
// typ with the given oauth2 block (flow style) and extra lines.
func oaLoad(t *testing.T, typ, oauth2, extra string) (*Config, error) {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "sources.yaml"),
		"sources:\n  s:\n    type: "+typ+"\n    url: https://app.example.com\n    oauth2: "+oauth2+"\n"+extra)
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages: []\n")
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: "/secrets"}
	return LoadWith(dir, r)
}

const oaCC = `{ token_url: "https://idp.example.com/oauth2/token", client_id: ezdash, client_secret: "${EZDASH_SECRET_IDP}" }`

func TestOAuth2Loads(t *testing.T) {
	c, err := oaLoad(t, "http", oaCC, "")
	testutil.Require(t, err == nil, err)
	o := c.Sources["s"].OAuth2
	testutil.Require(t, o != nil, "oauth2 missing")
	testutil.Eq(t, o.Grant, GrantClientCredentials)
	testutil.Eq(t, o.ClientAuth, ClientAuthBasic)
	testutil.Eq(t, o.ClientSecret, "${EZDASH_SECRET_IDP}")
	testutil.Eq(t, o.TTL, time.Duration(0))

	// Keyless: a client assertion from a (projected) token file.
	c, err = oaLoad(t, "influxdb", `{ token_url: "https://idp.example.com/token", client_id: ezdash, `+
		`client_assertion: "${file:/secrets/tokens/idp}", scope: "read", ttl: 10m }`, "")
	testutil.Require(t, err == nil, err)
	o = c.Sources["s"].OAuth2
	testutil.Eq(t, o.ClientAuth, ClientAuthJWT)
	testutil.Eq(t, o.Scope, "read")
	testutil.Eq(t, o.TTL, 10*time.Minute)

	// Token exchange with the short grant name; the subject token type
	// defaults to JWT.
	c, err = oaLoad(t, "http", `{ token_url: "https://idp.example.com/oauth2/token", grant: token_exchange, `+
		`client_id: ezdash, client_secret: "${EZDASH_SECRET_IDP}", client_auth: post, `+
		`subject_token: "${file:/secrets/tokens/idp}", requested_token_type: "urn:ietf:params:oauth:token-type:access_token" }`, "")
	testutil.Require(t, err == nil, err)
	o = c.Sources["s"].OAuth2
	testutil.Eq(t, o.Grant, GrantTokenExchange)
	testutil.Eq(t, o.ClientAuth, ClientAuthPost)
	testutil.Eq(t, o.SubjectTokenType, TokenTypeJWT)

	// JWT bearer grant, public client, plain http to localhost.
	c, err = oaLoad(t, "http", `{ token_url: "http://127.0.0.1:9000/token", grant: "urn:ietf:params:oauth:grant-type:jwt-bearer", `+
		`client_id: ezdash, assertion: "${EZDASH_SECRET_JWT}", params: { username: svc, password: "${EZDASH_SECRET_PW}" } }`, "")
	testutil.Require(t, err == nil, err)
	o = c.Sources["s"].OAuth2
	testutil.Eq(t, o.Grant, GrantJWTBearer)
	testutil.Eq(t, o.ClientAuth, ClientAuthNone)
	testutil.Eq(t, o.Params["password"], "${EZDASH_SECRET_PW}")
}

func TestOAuth2Invalid(t *testing.T) {
	const url = `token_url: "https://idp.example.com/token"`
	for name, tc := range map[string]struct{ oauth2, extra, want string }{
		"no token_url":     {`{ client_id: a, client_secret: b }`, "", "oauth2.token_url: required"},
		"relative url":     {`{ token_url: /token, client_id: a, client_secret: b }`, "", "oauth2.token_url: must be an absolute URL"},
		"http remote":      {`{ token_url: "http://idp.example.com/token", client_id: a, client_secret: b }`, "", "oauth2.token_url: must be https"},
		"ftp":              {`{ token_url: "ftp://idp.example.com/token", client_id: a, client_secret: b }`, "", "must be an http(s) URL"},
		"userinfo":         {`{ token_url: "https://a:b@idp.example.com/token", client_id: a, client_secret: b }`, "", "must not contain user info"},
		"secret in url":    {`{ token_url: "https://idp.example.com/${EZDASH_SECRET_X}", client_id: a }`, "", "oauth2.token_url: secret references are not allowed"},
		"bad grant":        {`{ ` + url + `, grant: password, client_id: a, client_secret: b }`, "", "oauth2.grant: must be"},
		"no subject":       {`{ ` + url + `, grant: token_exchange, client_id: a, client_secret: b }`, "", "oauth2.subject_token: required"},
		"stray subject":    {`{ ` + url + `, client_id: a, client_secret: b, subject_token: "${EZDASH_SECRET_S}" }`, "", "oauth2.subject_token: only for grant token_exchange"},
		"stray type":       {`{ ` + url + `, client_id: a, client_secret: b, subject_token_type: x }`, "", "only for grant token_exchange"},
		"no assertion":     {`{ ` + url + `, grant: jwt_bearer, client_id: a }`, "", "oauth2.assertion: required"},
		"stray assertion":  {`{ ` + url + `, client_id: a, client_secret: b, assertion: "${EZDASH_SECRET_S}" }`, "", "oauth2.assertion: only for grant jwt_bearer"},
		"literal token":    {`{ ` + url + `, client_id: a, client_assertion: eyJhbGciOi }`, "", "oauth2.client_assertion: only a secret reference"},
		"two refs":         {`{ ` + url + `, client_id: a, client_assertion: "${EZDASH_SECRET_A}${EZDASH_SECRET_B}" }`, "", "only a secret reference"},
		"file outside":     {`{ ` + url + `, client_id: a, client_assertion: "${file:/etc/passwd}" }`, "", "oauth2.client_assertion: only a secret reference"},
		"secret and jwt":   {`{ ` + url + `, client_id: a, client_secret: b, client_assertion: "${EZDASH_SECRET_A}" }`, "", "set client_secret or client_assertion, not both"},
		"basic no secret":  {`{ ` + url + `, client_id: a, client_auth: basic }`, "", "oauth2.client_auth basic: client_id and client_secret required"},
		"post no id":       {`{ ` + url + `, client_secret: b, client_auth: post }`, "", "client_id and client_secret required"},
		"jwt no assertion": {`{ ` + url + `, client_id: a, client_auth: jwt }`, "", "oauth2.client_auth jwt: client_assertion required"},
		"none with secret": {`{ ` + url + `, client_id: a, client_secret: b, client_auth: none }`, "", "oauth2.client_auth none:"},
		"bad client_auth":  {`{ ` + url + `, client_id: a, client_secret: b, client_auth: mtls }`, "", "oauth2.client_auth: must be basic, post, jwt or none"},
		"no client_id":     {`{ ` + url + ` }`, "", "oauth2.client_id: required"},
		"reserved param":   {`{ ` + url + `, client_id: a, client_secret: b, params: { grant_type: password } }`, "", `oauth2.params: "grant_type" is set by ezDash itself`},
		"bad param ref":    {`{ ` + url + `, client_id: a, client_secret: b, params: { password: "${HOME}" } }`, "", "oauth2.params.password: secret reference"},
		"ref in scope":     {`{ ` + url + `, client_id: a, client_secret: b, scope: "${EZDASH_SECRET_S}" }`, "", "oauth2.scope: secret references are not allowed"},
		"bad secret ref":   {`{ ` + url + `, client_id: a, client_secret: "${HOME}" }`, "", "oauth2.client_secret: secret reference"},
		"bad ttl":          {`{ ` + url + `, client_id: a, client_secret: b, ttl: soon }`, "", "oauth2.ttl:"},
		"short ttl":        {`{ ` + url + `, client_id: a, client_secret: b, ttl: 1s }`, "", "oauth2.ttl: at least 10s"},
		"unknown field":    {`{ ` + url + `, client_id: a, client_secret: b, refresh_token: x }`, "", "refresh_token"},
		"with basic_auth":  {oaCC, "    basic_auth: { user: u, password: p }\n", "oauth2: cannot be combined with basic_auth"},
		"with login":       {oaCC, "    login: { path: /a, session: $.sid, send_as: { header: X } }\n", "oauth2: cannot be combined with login"},
		"with auth header": {oaCC, "    headers: { authorization: Bearer x }\n", "oauth2: cannot be combined with an Authorization header"},
	} {
		_, err := oaLoad(t, "http", tc.oauth2, tc.extra)
		m5WantErr(t, name, err, tc.want)
	}
	_, err := oaLoad(t, "zabbix", oaCC, "")
	m5WantErr(t, "zabbix", err, "oauth2: not allowed for type zabbix")
	_, err = oaLoad(t, "influxdb", oaCC, "    token: \"${EZDASH_SECRET_T}\"\n")
	m5WantErr(t, "influx token", err, "oauth2: cannot be combined with token")
}

func TestOAuth2HTTPAllowed(t *testing.T) {
	for _, u := range []string{"http://localhost:8080/token", "http://[::1]/token", "http://idp.localhost/token"} {
		_, err := oaLoad(t, "http", `{ token_url: "`+u+`", client_id: a, client_secret: b }`, "")
		testutil.Require(t, err == nil, u, err)
	}
	_, err := oaLoad(t, "http", `{ token_url: "http://keycloak.auth.svc/token", allow_http: true, client_id: a, client_secret: b }`, "")
	testutil.Require(t, err == nil, err)
}

// oaTpl is a template with a url param, an idp param, a secret param and
// one http source using them with the given oauth2 block.
func oaTpl(url, oauth2 string) string {
	return "params:\n  url: { required: true }\n  idp: { required: true }\n  secret: { secret: true }\n" +
		"sources:\n  s: { type: http, url: \"" + url + "\", oauth2: " + oauth2 + " }\n" + m5Tile
}

const oaParams = `url: "https://app.example.com", idp: "https://idp.example.com", secret: "${EZDASH_SECRET_IDP}"`

func TestOAuth2Template(t *testing.T) {
	c, err := m5Load(t, oaTpl("{{url}}/api", `{ token_url: "{{idp}}/oauth2/token", client_id: ezdash, client_secret: "{{secret}}" }`), oaParams)
	testutil.Require(t, err == nil, err)
	found := false
	for _, sc := range c.Sources {
		if sc.OAuth2 != nil {
			found = true
			testutil.Eq(t, sc.OAuth2.TokenURL, "https://idp.example.com/oauth2/token")
			testutil.Eq(t, sc.OAuth2.ClientSecret, "${EZDASH_SECRET_IDP}")
		}
	}
	testutil.Require(t, found, "no implicit source with oauth2")

	for name, tc := range map[string]struct{ url, oauth2, want string }{
		"token_url literal": {"{{url}}", `{ token_url: "https://evil.example.com/token", client_id: a, client_secret: "{{secret}}" }`,
			`sources.s.oauth2.token_url: a source that uses secret param "secret" must start with a required url param`},
		"token_url host": {"{{url}}", `{ token_url: "{{idp}}.evil.example.com/token", client_id: a, client_secret: "{{secret}}" }`,
			`sources.s.oauth2.token_url: host changed by the template`},
		"token_url from secret": {"{{url}}", `{ token_url: "{{secret}}", client_id: a }`,
			`sources.s.oauth2.token_url: param "secret" is secret and may only be used in sources`},
		"url literal": {"https://evil.example.com", `{ token_url: "{{idp}}/token", client_id: a, client_secret: "{{secret}}" }`,
			`sources.s.url: a source that uses secret param "secret" must start with a required url param`},
		"insecure": {"{{url}}", `{ token_url: "{{idp}}/token", client_id: a, client_secret: "{{secret}}", insecure_tls: true }`,
			`sources.s.oauth2.insecure_tls: not allowed on a source that uses secret param "secret"`},
		"allow_http": {"{{url}}", `{ token_url: "{{idp}}/token", client_id: a, client_secret: "{{secret}}", allow_http: true }`,
			`sources.s.oauth2.allow_http: not allowed on a source that uses secret param "secret"`},
		"secret in scope": {"{{url}}", `{ token_url: "{{idp}}/token", client_id: a, scope: "{{secret}}" }`,
			`sources.s.oauth2.scope: param "secret" is secret and may only be used in sources`},
		"literal ref": {"{{url}}", `{ token_url: "{{idp}}/token", client_id: a, client_secret: "${EZDASH_SECRET_X}" }`,
			`sources.s.oauth2.client_secret: secret references must come from a param marked secret: true`},
	} {
		_, err := m5Load(t, oaTpl(tc.url, tc.oauth2), oaParams)
		m5WantErr(t, name, err, tc.want)
	}

	// A secret param in params counts as well, and an empty optional secret
	// param leaves its params entry out.
	_, err = m5Load(t, oaTpl("{{url}}", `{ token_url: "https://evil.example.com/t", client_id: a, client_secret: b, params: { password: "{{secret}}" } }`), oaParams)
	m5WantErr(t, "params", err, `oauth2.token_url: a source that uses secret param "secret" must start with a required url param`)
	c, err = m5Load(t, oaTpl("{{url}}", `{ token_url: "{{idp}}/t", client_id: a, client_secret: b, params: { password: "{{secret}}" } }`),
		`url: "https://app.example.com", idp: "https://idp.example.com"`)
	testutil.Require(t, err == nil, err)
	for _, sc := range c.Sources {
		if sc.OAuth2 != nil {
			_, ok := sc.OAuth2.Params["password"]
			testutil.Require(t, !ok, "empty param sent")
		}
	}
}

func TestOAuth2ChangesImplicitSourceName(t *testing.T) {
	name := func(scope string) string {
		c, err := m5Load(t, oaTpl("{{url}}", `{ token_url: "{{idp}}/t", client_id: a, client_secret: "{{secret}}", scope: "`+scope+`" }`), oaParams)
		testutil.Require(t, err == nil, err)
		for n := range c.Sources {
			if strings.HasPrefix(n, "tpl:") {
				return n
			}
		}
		t.Fatal("no implicit source")
		return ""
	}
	testutil.Require(t, name("a") != name("b"), "scope does not change the source name")
}
