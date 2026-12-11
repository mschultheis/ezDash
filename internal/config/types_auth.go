package config

import (
	"net/netip"
	"time"
)

// AuthConfig is the validated auth section of ezdash.yaml.
type AuthConfig struct {
	// Mode is "" or "none" (sign-in deliberately disabled; never combined
	// with Proxy, Login or OIDC).
	Mode  string
	Proxy *ProxyAuth
	// TrustedProxies are the peers whose X-Forwarded-For is believed (client
	// IP for the login rate limit). It defaults to Proxy.Trusted when
	// auth.trusted_proxies is absent; an explicit empty list trusts none.
	TrustedProxies []netip.Prefix
	Login          *LoginAuth
	OIDC           *OIDCAuth
	Editors        Editors
	PublicView     bool
}

// Configured reports whether any sign-in method is set up. Mode "none" never
// has one.
func (a AuthConfig) Configured() bool { return a.Proxy != nil || a.Login != nil || a.OIDC != nil }

// ProxyAuth trusts identity headers from reverse proxies in Trusted.
type ProxyAuth struct {
	Trusted                  []netip.Prefix
	UserHeader, GroupsHeader string
}

// LoginAuth is the built-in single-account login. PasswordHash stays an
// unresolved secret reference.
type LoginAuth struct {
	Username, PasswordHash string
	Session                time.Duration
}

// OIDCAuth is native OpenID Connect sign-in (authorization code flow with
// PKCE). ClientSecret stays an unresolved secret reference and may be empty
// for a public client.
type OIDCAuth struct {
	Issuer, ClientID, ClientSecret string
	// RedirectURL is the callback URL registered at the provider; empty means
	// derived from the request (scheme + Host + /api/auth/oidc/callback).
	RedirectURL                string
	Scopes                     []string
	UsernameClaim, GroupsClaim string
	ButtonLabel                string
	Session                    time.Duration
	ProviderLogout             bool
	PostLogoutRedirectURL      string
}

// Editors lists who may edit; everyone else authenticated is a viewer.
type Editors struct{ Users, Groups []string }
