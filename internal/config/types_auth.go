package config

import (
	"net/netip"
	"time"
)

// AuthConfig is the validated auth section of ezdash.yaml.
type AuthConfig struct {
	// Mode is "" or "none" (sign-in deliberately disabled; never combined
	// with Proxy or Login).
	Mode       string
	Proxy      *ProxyAuth
	Login      *LoginAuth
	Editors    Editors
	PublicView bool
}

// Configured reports whether any sign-in method is set up. Mode "none" never
// has one.
func (a AuthConfig) Configured() bool { return a.Proxy != nil || a.Login != nil }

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

// Editors lists who may edit; everyone else authenticated is a viewer.
type Editors struct{ Users, Groups []string }
