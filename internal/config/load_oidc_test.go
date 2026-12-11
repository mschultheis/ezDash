package config

import (
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func oidcAuth(t *testing.T, src string) (AuthConfig, error) {
	t.Helper()
	var raw rawAuth
	if err := yaml.Unmarshal([]byte(src), &raw); err != nil {
		t.Fatal(err)
	}
	return buildAuth(raw, authResolver())
}

func TestOIDCDefaults(t *testing.T) {
	a, err := oidcAuth(t, `
oidc:
  issuer: https://auth.example.com/application/o/ezdash/
  client_id: ezdash
  client_secret: ${file:/secrets/oidc}
`)
	testutil.Require(t, err == nil, err)
	testutil.Require(t, a.Configured(), "oidc must count as configured")
	o := a.OIDC
	testutil.Eq(t, o.Scopes, []string{"openid", "profile", "email", "groups"})
	testutil.Eq(t, o.UsernameClaim, "preferred_username")
	testutil.Eq(t, o.GroupsClaim, "groups")
	testutil.Eq(t, o.Session, 24*time.Hour)
	testutil.Eq(t, o.RedirectURL, "")
	testutil.Eq(t, o.ClientSecret, "${file:/secrets/oidc}")
}

func TestOIDCFull(t *testing.T) {
	a, err := oidcAuth(t, `
oidc:
  issuer: https://kc.example.com/realms/home
  client_id: ezdash
  redirect_url: https://dash.example.com/api/auth/oidc/callback
  scopes: [openid, profile]
  username_claim: email
  groups_claim: realm_access.roles
  button_label: Keycloak
  session: 8h
  provider_logout: true
  post_logout_redirect_url: https://dash.example.com/
login:
  password_hash: ${file:/secrets/hash}
`)
	testutil.Require(t, err == nil, err)
	o := a.OIDC
	testutil.Eq(t, o.ClientSecret, "") // public client
	testutil.Eq(t, o.Scopes, []string{"openid", "profile"})
	testutil.Eq(t, o.UsernameClaim, "email")
	testutil.Eq(t, o.GroupsClaim, "realm_access.roles")
	testutil.Eq(t, o.ButtonLabel, "Keycloak")
	testutil.Eq(t, o.Session, 8*time.Hour)
	testutil.Require(t, o.ProviderLogout, "provider_logout")
	testutil.Require(t, a.Login != nil, "login must combine with oidc")
}

func TestOIDCLocalhostHTTP(t *testing.T) {
	_, err := oidcAuth(t, "oidc: {issuer: 'http://127.0.0.1:9000', client_id: x}")
	testutil.Require(t, err == nil, err)
	_, err = oidcAuth(t, "oidc: {issuer: 'http://localhost:9000/realms/x', client_id: x}")
	testutil.Require(t, err == nil, err)
}

func TestOIDCRejects(t *testing.T) {
	cases := map[string]string{
		"oidc: {client_id: x}": "auth.oidc.issuer: is required",
		"oidc: {issuer: 'http://auth.example.com', client_id: x}":                                                   "must use https",
		"oidc: {issuer: 'ftp://auth.example.com', client_id: x}":                                                    "must use https",
		"oidc: {issuer: 'https://auth.example.com?x=1', client_id: x}":                                              "query or fragment",
		"oidc: {issuer: 'https://auth.example.com'}":                                                                "auth.oidc.client_id is required",
		"oidc: {issuer: 'https://auth.example.com', client_id: x, client_secret: s3}":                               "auth.oidc.client_secret must be a secret reference",
		"oidc: {issuer: 'https://auth.example.com', client_id: x, client_secret: 'a${file:/secrets/x}'}":            "must be a secret reference",
		"oidc: {issuer: 'https://auth.example.com', client_id: x, client_secret: '${file:/etc/x}'}":                 "auth.oidc.client_secret",
		"oidc: {issuer: 'https://auth.example.com', client_id: x, scopes: [profile]}":                               "must contain \"openid\"",
		"oidc: {issuer: 'https://auth.example.com', client_id: x, redirect_url: 'https://d.example.com/cb'}":        "must end in /api/auth/oidc/callback",
		"oidc: {issuer: 'https://auth.example.com', client_id: x, session: -1h}":                                    "auth.oidc.session",
		"oidc: {issuer: 'https://auth.example.com', client_id: x, button_label: '" + strings.Repeat("x", 65) + "'}": "button_label",
		"mode: none\noidc: {issuer: 'https://auth.example.com', client_id: x}":                                      "cannot be combined",
	}
	for src, want := range cases {
		_, err := oidcAuth(t, src)
		testutil.Require(t, err != nil, src, ": expected error")
		testutil.Require(t, strings.Contains(err.Error(), want), src, ": got ", err)
		testutil.Require(t, !strings.Contains(err.Error(), "s3"), "error leaks the secret: ", err)
	}
}
