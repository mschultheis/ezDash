package config

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func authResolver() secrets.Resolver {
	return secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: "/secrets"}
}

func TestAuthDefaults(t *testing.T) {
	s, err := LoadSettings("testdata/valid", authResolver())
	testutil.Require(t, err == nil, err)
	testutil.Require(t, !s.Auth.Configured(), "auth must not be configured")
	testutil.Require(t, !s.Auth.PublicView, "public_view must default to false")
}

func TestAuthFull(t *testing.T) {
	s, err := LoadSettings("testdata/auth-full", authResolver())
	testutil.Require(t, err == nil, err)
	a := s.Auth
	testutil.Require(t, a.Configured(), "expected configured")
	testutil.Eq(t, a.Proxy.Trusted, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})
	testutil.Eq(t, a.Proxy.UserHeader, "X-User")
	testutil.Eq(t, a.Proxy.GroupsHeader, "X-Groups")
	testutil.Eq(t, a.Login.Username, "root")
	testutil.Eq(t, a.Login.PasswordHash, "${file:/secrets/admin-hash}")
	testutil.Eq(t, a.Login.Session, 720*time.Hour)
	testutil.Eq(t, a.Editors, Editors{Users: []string{"carol"}, Groups: []string{"admins"}})
	testutil.Require(t, !a.PublicView, "public_view must be false when absent")
}

func TestAuthHeaderAndLoginDefaults(t *testing.T) {
	s, err := LoadSettings("testdata/auth-defaults", authResolver())
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s.Auth.Proxy.UserHeader, "Remote-User")
	testutil.Eq(t, s.Auth.Proxy.GroupsHeader, "Remote-Groups")
	testutil.Eq(t, s.Auth.Login.Username, "admin")
	testutil.Eq(t, s.Auth.Login.Session, 720*time.Hour)
}

func TestAuthRejects(t *testing.T) {
	cases := map[string]string{
		"auth-bad-cidr":      "ezdash.yaml: auth.proxy.trusted[0]",
		"auth-empty-trusted": "ezdash.yaml: auth.proxy.trusted",
		"auth-plain-hash":    "ezdash.yaml: auth.login.password_hash must be a secret reference",
		"auth-bad-ref":       "ezdash.yaml: auth.login.password_hash",
		"auth-neg-session":   "ezdash.yaml: auth.login.session",
		"auth-unknown-field": "foo",
		"auth-empty-editor":  "ezdash.yaml: auth.editors.users",
	}
	for dir, want := range cases {
		_, err := LoadSettings("testdata/"+dir, authResolver())
		testutil.Require(t, err != nil, dir, ": expected error")
		testutil.Require(t, strings.Contains(err.Error(), want), dir, ": ", err)
		testutil.Require(t, strings.HasPrefix(err.Error(), "ezdash.yaml"), dir, ": ", err)
		testutil.Require(t, !strings.Contains(err.Error(), "$2a$10$abc"), dir, ": leaked hash: ", err)
	}
}

func TestAuthModeNone(t *testing.T) {
	s, err := LoadSettings("testdata/auth-mode-none", authResolver())
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s.Auth.Mode, "none")
	testutil.Require(t, !s.Auth.Configured(), "mode none must not count as configured")

	s, err = LoadSettings("testdata/valid", authResolver())
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s.Auth.Mode, "")
}

func TestAuthModeRejects(t *testing.T) {
	cases := map[string]string{
		"auth-mode-proxy": "ezdash.yaml: auth.mode: none cannot be combined with proxy, login or oidc",
		"auth-mode-login": "ezdash.yaml: auth.mode: none cannot be combined with proxy, login or oidc",
		"auth-mode-bad":   "ezdash.yaml: auth.mode: ",
	}
	for dir, want := range cases {
		_, err := LoadSettings("testdata/"+dir, authResolver())
		testutil.Require(t, err != nil, dir, ": expected error")
		testutil.Require(t, strings.HasPrefix(err.Error(), want), dir, ": ", err)
	}
}

func TestLoadSettingsOnly(t *testing.T) {
	dir := newDir(t)
	writeFile(t, dir+"/ezdash.yaml", "title: X\n")
	writeFile(t, dir+"/dashboard.yaml", "pages: [ {name: X")
	s, err := LoadSettings(dir, authResolver())
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s.Title, "X")
}

func TestTrustedProxiesDefault(t *testing.T) {
	s, err := LoadSettings("testdata/auth-tp-default", authResolver())
	testutil.Require(t, err == nil, err)
	want := []netip.Prefix{netip.MustParsePrefix("192.168.1.5/32"), netip.MustParsePrefix("10.0.0.0/8")}
	testutil.Eq(t, s.Auth.Proxy.Trusted, want)
	testutil.Eq(t, s.Auth.TrustedProxies, want)
}

func TestTrustedProxiesOnly(t *testing.T) {
	s, err := LoadSettings("testdata/auth-tp-only", authResolver())
	testutil.Require(t, err == nil, err)
	testutil.Require(t, s.Auth.Proxy == nil, "no proxy block expected")
	testutil.Require(t, !s.Auth.Configured(), "trusted_proxies alone must not configure auth")
	testutil.Eq(t, s.Auth.TrustedProxies, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})
}

func TestTrustedProxiesExplicitEmpty(t *testing.T) {
	s, err := LoadSettings("testdata/auth-tp-empty", authResolver())
	testutil.Require(t, err == nil, err)
	testutil.Require(t, s.Auth.TrustedProxies != nil && len(s.Auth.TrustedProxies) == 0, "explicit [] must stay empty, not default")
	testutil.Eq(t, len(s.Auth.Proxy.Trusted), 1)
}

func TestTrustedProxiesMapped(t *testing.T) {
	s, err := LoadSettings("testdata/auth-tp-mapped", authResolver())
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s.Auth.TrustedProxies, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})
}
