package main

import (
	"log/slog"
	"net/netip"

	"github.com/mschultheis/ezdash/internal/config"
)

// warnAuthInactive logs a warning when auth.public_view or auth.editors is
// set although no sign-in method (proxy, login or oidc) is configured: then they
// have no effect and the dashboard is open to anyone who can reach it.
func warnAuthInactive(log *slog.Logger, c *config.Config) {
	if c == nil {
		return
	}
	a := c.Settings.Auth
	if a.Configured() {
		return
	}
	if a.PublicView || len(a.Editors.Users) > 0 || len(a.Editors.Groups) > 0 {
		log.Warn("auth is not active: auth.public_view and auth.editors have no effect without auth.proxy, auth.login or auth.oidc")
	}
}

// warnTrustAll logs a warning for every trusted-proxy list that contains a
// zero-length prefix (0.0.0.0/0, ::/0): then every client counts as a proxy.
func warnTrustAll(log *slog.Logger, c *config.Config) {
	if c == nil {
		return
	}
	a := c.Settings.Auth
	var lists = []struct {
		key  string
		list []netip.Prefix
	}{{"auth.trusted_proxies", a.TrustedProxies}}
	if a.Proxy != nil {
		lists = append(lists, struct {
			key  string
			list []netip.Prefix
		}{"auth.proxy.trusted", a.Proxy.Trusted})
	}
	for _, l := range lists {
		for _, p := range l.list {
			if p.Bits() == 0 {
				log.Warn("auth: " + l.key + " contains " + p.String() + ": every client is trusted")
			}
		}
	}
}
