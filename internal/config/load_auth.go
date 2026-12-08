package config

import (
	"errors"
	"fmt"
	"net/netip"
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
	Editors struct {
		Users  []string `yaml:"users"`
		Groups []string `yaml:"groups"`
	} `yaml:"editors"`
	PublicView bool `yaml:"public_view"`
}

var secretRef = regexp.MustCompile(`\$\{[^}]*\}`)

// buildAuth validates the auth section. Errors never contain the
// password_hash value.
func buildAuth(raw rawAuth, r secrets.Resolver) (AuthConfig, error) {
	a := AuthConfig{PublicView: raw.PublicView}
	switch raw.Mode {
	case "":
	case "none":
		if raw.Proxy != nil || raw.Login != nil {
			return a, errors.New("ezdash.yaml: auth.mode: none cannot be combined with proxy or login")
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
		if !strings.Contains(la.PasswordHash, "${") || strings.TrimSpace(secretRef.ReplaceAllString(la.PasswordHash, "")) != "" {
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
	var err error
	if a.Editors.Users, err = cleanList(raw.Editors.Users); err != nil {
		return a, fmt.Errorf("ezdash.yaml: auth.editors.users: %w", err)
	}
	if a.Editors.Groups, err = cleanList(raw.Editors.Groups); err != nil {
		return a, fmt.Errorf("ezdash.yaml: auth.editors.groups: %w", err)
	}
	return a, nil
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
