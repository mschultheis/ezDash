package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
)

type rawAuth struct {
	Mode string `yaml:"mode"`
	// TrustedProxies is a pointer so that an absent key (default to
	// proxy.trusted) differs from an explicit empty list (trust none).
	TrustedProxies *[]string `yaml:"trusted_proxies"`
	Proxy          *struct {
		Trusted      []string `yaml:"trusted"`
		UserHeader   string   `yaml:"user_header"`
		GroupsHeader string   `yaml:"groups_header"`
	} `yaml:"proxy"`
	Login *struct {
		Username     string `yaml:"username"`
		PasswordHash string `yaml:"password_hash"`
		Session      string `yaml:"session"`
	} `yaml:"login"`
	OIDC    *rawOIDC `yaml:"oidc"`
	Editors struct {
		Users  []string `yaml:"users"`
		Groups []string `yaml:"groups"`
	} `yaml:"editors"`
	PublicView bool `yaml:"public_view"`
}

type rawOIDC struct {
	Issuer                string    `yaml:"issuer"`
	ClientID              string    `yaml:"client_id"`
	ClientSecret          string    `yaml:"client_secret"`
	RedirectURL           string    `yaml:"redirect_url"`
	Scopes                *[]string `yaml:"scopes"`
	UsernameClaim         string    `yaml:"username_claim"`
	GroupsClaim           string    `yaml:"groups_claim"`
	ButtonLabel           string    `yaml:"button_label"`
	Session               string    `yaml:"session"`
	ProviderLogout        bool      `yaml:"provider_logout"`
	PostLogoutRedirectURL string    `yaml:"post_logout_redirect_url"`
}

var secretRef = regexp.MustCompile(`\$\{[^}]*\}`)

// isSecretRef reports whether v consists of secret references only.
func isSecretRef(v string) bool {
	return strings.Contains(v, "${") && strings.TrimSpace(secretRef.ReplaceAllString(v, "")) == ""
}

// buildAuth validates the auth section. Errors never contain the
// password_hash value.
func buildAuth(raw rawAuth, r secrets.Resolver) (AuthConfig, error) {
	a := AuthConfig{PublicView: raw.PublicView}
	switch raw.Mode {
	case "":
	case "none":
		if raw.Proxy != nil || raw.Login != nil || raw.OIDC != nil {
			return a, errors.New("ezdash.yaml: auth.mode: none cannot be combined with proxy, login or oidc")
		}
		a.Mode = "none"
	default:
		return a, fmt.Errorf("ezdash.yaml: auth.mode: unknown value %q (only \"none\" is allowed)", raw.Mode)
	}
	if p := raw.Proxy; p != nil {
		if len(p.Trusted) == 0 {
			return a, errors.New("ezdash.yaml: auth.proxy.trusted: at least one CIDR is required")
		}
		pa := &ProxyAuth{UserHeader: p.UserHeader, GroupsHeader: p.GroupsHeader}
		var err error
		if pa.Trusted, err = parseCIDRs("auth.proxy.trusted", p.Trusted); err != nil {
			return a, err
		}
		if pa.UserHeader == "" {
			pa.UserHeader = "Remote-User"
		}
		if pa.GroupsHeader == "" {
			pa.GroupsHeader = "Remote-Groups"
		}
		a.Proxy = pa
	}
	if raw.TrustedProxies != nil {
		tp, err := parseCIDRs("auth.trusted_proxies", *raw.TrustedProxies)
		if err != nil {
			return a, err
		}
		a.TrustedProxies = tp
		if tp == nil {
			a.TrustedProxies = []netip.Prefix{}
		}
	} else if a.Proxy != nil {
		a.TrustedProxies = slices.Clone(a.Proxy.Trusted)
	}
	if l := raw.Login; l != nil {
		la := &LoginAuth{Username: l.Username, PasswordHash: l.PasswordHash}
		if la.Username == "" {
			la.Username = "admin"
		}
		if !isSecretRef(la.PasswordHash) {
			return a, errors.New("ezdash.yaml: auth.login.password_hash must be a secret reference (${EZDASH_SECRET_...} or ${file:...})")
		}
		if err := r.Check(la.PasswordHash); err != nil {
			return a, fmt.Errorf("ezdash.yaml: auth.login.password_hash: %w", err)
		}
		d, err := parseDur(l.Session, 720*time.Hour)
		if err != nil {
			return a, fmt.Errorf("ezdash.yaml: auth.login.session: %w", err)
		}
		la.Session = d
		a.Login = la
	}
	if raw.OIDC != nil {
		o, err := buildOIDC(*raw.OIDC, r)
		if err != nil {
			return a, err
		}
		a.OIDC = o
	}
	var err error
	if a.Editors.Users, err = cleanList(raw.Editors.Users); err != nil {
		return a, fmt.Errorf("ezdash.yaml: auth.editors.users: %w", err)
	}
	if a.Editors.Groups, err = cleanList(raw.Editors.Groups); err != nil {
		return a, fmt.Errorf("ezdash.yaml: auth.editors.groups: %w", err)
	}
	return a, nil
}

// buildOIDC validates auth.oidc. Errors never contain the client_secret value.
func buildOIDC(raw rawOIDC, r secrets.Resolver) (*OIDCAuth, error) {
	o := &OIDCAuth{
		Issuer:                strings.TrimSpace(raw.Issuer),
		ClientID:              strings.TrimSpace(raw.ClientID),
		ClientSecret:          raw.ClientSecret,
		RedirectURL:           strings.TrimSpace(raw.RedirectURL),
		UsernameClaim:         strings.TrimSpace(raw.UsernameClaim),
		GroupsClaim:           strings.TrimSpace(raw.GroupsClaim),
		ButtonLabel:           strings.TrimSpace(raw.ButtonLabel),
		ProviderLogout:        raw.ProviderLogout,
		PostLogoutRedirectURL: strings.TrimSpace(raw.PostLogoutRedirectURL),
	}
	if err := checkOIDCURL(o.Issuer, true); err != nil {
		return nil, fmt.Errorf("ezdash.yaml: auth.oidc.issuer: %w", err)
	}
	if o.ClientID == "" {
		return nil, errors.New("ezdash.yaml: auth.oidc.client_id is required")
	}
	if o.ClientSecret != "" {
		if !isSecretRef(o.ClientSecret) {
			return nil, errors.New("ezdash.yaml: auth.oidc.client_secret must be a secret reference (${EZDASH_SECRET_...} or ${file:...})")
		}
		if err := r.Check(o.ClientSecret); err != nil {
			return nil, fmt.Errorf("ezdash.yaml: auth.oidc.client_secret: %w", err)
		}
	}
	if o.RedirectURL != "" {
		if err := checkOIDCURL(o.RedirectURL, false); err != nil {
			return nil, fmt.Errorf("ezdash.yaml: auth.oidc.redirect_url: %w", err)
		}
		if !strings.HasSuffix(o.RedirectURL, OIDCCallbackPath) {
			return nil, fmt.Errorf("ezdash.yaml: auth.oidc.redirect_url must end in %s", OIDCCallbackPath)
		}
	}
	if o.PostLogoutRedirectURL != "" {
		if err := checkOIDCURL(o.PostLogoutRedirectURL, false); err != nil {
			return nil, fmt.Errorf("ezdash.yaml: auth.oidc.post_logout_redirect_url: %w", err)
		}
	}
	o.Scopes = []string{"openid", "profile", "email", "groups"}
	if raw.Scopes != nil {
		sc, err := cleanList(*raw.Scopes)
		if err != nil {
			return nil, fmt.Errorf("ezdash.yaml: auth.oidc.scopes: %w", err)
		}
		if !slices.Contains(sc, "openid") {
			return nil, errors.New("ezdash.yaml: auth.oidc.scopes must contain \"openid\"")
		}
		o.Scopes = sc
	}
	if o.UsernameClaim == "" {
		o.UsernameClaim = "preferred_username"
	}
	if o.GroupsClaim == "" {
		o.GroupsClaim = "groups"
	}
	if len(o.ButtonLabel) > 64 {
		return nil, errors.New("ezdash.yaml: auth.oidc.button_label: at most 64 bytes")
	}
	d, err := parseDur(raw.Session, 24*time.Hour)
	if err != nil {
		return nil, fmt.Errorf("ezdash.yaml: auth.oidc.session: %w", err)
	}
	o.Session = d
	return o, nil
}

// OIDCCallbackPath is the path of the OIDC redirect (callback) endpoint.
const OIDCCallbackPath = "/api/auth/oidc/callback"

// checkOIDCURL accepts absolute https URLs, and http URLs whose host is a
// loopback address or localhost (local testing). An issuer may not carry a
// query or fragment.
func checkOIDCURL(v string, issuer bool) error {
	if v == "" {
		return errors.New("is required")
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.User != nil {
		return errors.New("must be an absolute URL")
	}
	switch u.Scheme {
	case "https":
	case "http":
		h := u.Hostname()
		if ip, err := netip.ParseAddr(h); !(h == "localhost" || err == nil && ip.IsLoopback()) {
			return errors.New("must use https (http only for localhost)")
		}
	default:
		return errors.New("must use https")
	}
	if issuer && (u.RawQuery != "" || u.Fragment != "") {
		return errors.New("must not contain a query or fragment")
	}
	return nil
}

// parseCIDRs parses CIDRs, masks them and rewrites IPv4-mapped IPv6 prefixes
// (::ffff:a.b.c.d/n, n >= 96) to plain IPv4 prefixes, because peers are
// matched unmapped.
func parseCIDRs(key string, in []string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for i, s := range in {
		pre, err := netip.ParsePrefix(strings.TrimSpace(s))
		if err != nil {
			return nil, fmt.Errorf("ezdash.yaml: %s[%d]: invalid CIDR %q", key, i, s)
		}
		pre = pre.Masked()
		if a := pre.Addr(); a.Is4In6() && pre.Bits() >= 96 {
			pre = netip.PrefixFrom(a.Unmap(), pre.Bits()-96)
		}
		out = append(out, pre)
	}
	return out, nil
}

func cleanList(in []string) ([]string, error) {
	var out []string
	for i, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, fmt.Errorf("entry %d is empty", i)
		}
		out = append(out, s)
	}
	return out, nil
}
