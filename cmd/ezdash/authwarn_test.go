package main

import (
	"bytes"
	"log/slog"
	"net/netip"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// auth.public_view or auth.editors without proxy or login has no effect:
// warn about it (a log line, not an error).
func TestWarnAuthInactive(t *testing.T) {
	cases := []struct {
		name string
		auth config.AuthConfig
		warn bool
	}{
		{"public_view only", config.AuthConfig{PublicView: true}, true},
		{"editors users only", config.AuthConfig{Editors: config.Editors{Users: []string{"a"}}}, true},
		{"editors groups only", config.AuthConfig{Editors: config.Editors{Groups: []string{"g"}}}, true},
		{"nothing set", config.AuthConfig{}, false},
		{"with login", config.AuthConfig{PublicView: true, Login: &config.LoginAuth{Username: "a"}}, false},
		{"with proxy", config.AuthConfig{Editors: config.Editors{Users: []string{"a"}},
			Proxy: &config.ProxyAuth{Trusted: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}}, false},
	}
	for _, c := range cases {
		var buf bytes.Buffer
		log := slog.New(slog.NewTextHandler(&buf, nil))
		warnAuthInactive(log, &config.Config{Settings: config.Settings{Auth: c.auth}})
		out := buf.String()
		if c.warn {
			testutil.Require(t, strings.Contains(out, "level=WARN") && strings.Contains(out, "not active"), c.name, ": ", out)
		} else {
			testutil.Eq(t, out, "")
		}
	}
	warnAuthInactive(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), nil) // degraded start: no panic
}

func TestWarnTrustAll(t *testing.T) {
	pf := netip.MustParsePrefix
	cases := []struct {
		name string
		auth config.AuthConfig
		want []string
	}{
		{"none", config.AuthConfig{TrustedProxies: []netip.Prefix{pf("10.0.0.0/8")},
			Proxy: &config.ProxyAuth{Trusted: []netip.Prefix{pf("10.0.0.0/8")}}}, nil},
		{"trusted_proxies v4", config.AuthConfig{TrustedProxies: []netip.Prefix{pf("0.0.0.0/0")}},
			[]string{"auth: auth.trusted_proxies contains 0.0.0.0/0: every client is trusted"}},
		{"proxy.trusted v6", config.AuthConfig{Proxy: &config.ProxyAuth{Trusted: []netip.Prefix{pf("::/0")}}},
			[]string{"auth: auth.proxy.trusted contains ::/0: every client is trusted"}},
		{"both", config.AuthConfig{TrustedProxies: []netip.Prefix{pf("0.0.0.0/0")},
			Proxy: &config.ProxyAuth{Trusted: []netip.Prefix{pf("::/0")}}},
			[]string{"auth.trusted_proxies contains 0.0.0.0/0", "auth.proxy.trusted contains ::/0"}},
	}
	for _, c := range cases {
		var buf bytes.Buffer
		warnTrustAll(slog.New(slog.NewTextHandler(&buf, nil)), &config.Config{Settings: config.Settings{Auth: c.auth}})
		out := buf.String()
		if len(c.want) == 0 {
			testutil.Eq(t, out, "")
		}
		for _, w := range c.want {
			testutil.Require(t, strings.Contains(out, "level=WARN") && strings.Contains(out, w), c.name, ": ", out)
		}
	}
	warnTrustAll(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), nil)
}
