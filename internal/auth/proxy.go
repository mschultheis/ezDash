package auth

import (
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"github.com/mschultheis/ezdash/internal/config"
)

// remoteAddr parses r.RemoteAddr ("ip:port" or bare ip), unmapping
// IPv4-in-IPv6. It returns the zero Addr if unparseable.
func remoteAddr(r *http.Request) netip.Addr {
	if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return ap.Addr().Unmap()
	}
	if a, err := netip.ParseAddr(r.RemoteAddr); err == nil {
		return a.Unmap()
	}
	return netip.Addr{}
}

// fromTrustedProxy reports whether r comes directly from a configured proxy.
func fromTrustedProxy(cfg *config.AuthConfig, r *http.Request) bool {
	if cfg == nil || cfg.Proxy == nil {
		return false
	}
	a := remoteAddr(r)
	if !a.IsValid() {
		return false
	}
	for _, p := range cfg.Proxy.Trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// singleHeader returns the value of header name (case-insensitive, as
// http.Header.Get). If the header is sent several times, the values must all
// be identical; otherwise ok is false and the caller treats the request as
// anonymous, because we cannot know which value the proxy meant.
func singleHeader(r *http.Request, name string) (v string, ok bool) {
	vals := r.Header.Values(name)
	if len(vals) == 0 {
		return "", true
	}
	for _, x := range vals[1:] {
		if x != vals[0] {
			return "", false
		}
	}
	return vals[0], true
}

// identifyProxy returns the proxy principal. handled is true when the
// request's outcome is decided here: a principal was found, or the proxy sent
// ambiguous (conflicting duplicate) identity headers, which yields anonymous.
func (s *Service) identifyProxy(cfg *config.AuthConfig, r *http.Request) (p Principal, handled bool) {
	if !fromTrustedProxy(cfg, r) {
		return Principal{}, false
	}
	user, ok := singleHeader(r, cfg.Proxy.UserHeader)
	if !ok {
		return anonymous(cfg), true
	}
	user = strings.TrimSpace(user)
	if user == "" {
		return Principal{}, false
	}
	rawGroups, ok := singleHeader(r, cfg.Proxy.GroupsHeader)
	if !ok {
		return anonymous(cfg), true
	}
	var groups []string
	for g := range strings.SplitSeq(rawGroups, ",") {
		if g = strings.TrimSpace(g); g != "" {
			groups = append(groups, g)
		}
	}
	return Principal{User: user, Groups: groups, Method: "proxy", Role: editorRole(cfg, user, groups)}, true
}

// editorRole returns RoleEditor when user or one of groups is listed in
// auth.editors, else RoleViewer.
func editorRole(cfg *config.AuthConfig, user string, groups []string) Role {
	if slices.Contains(cfg.Editors.Users, user) || slices.ContainsFunc(groups, func(g string) bool {
		return slices.Contains(cfg.Editors.Groups, g)
	}) {
		return RoleEditor
	}
	return RoleViewer
}

// fromForwardingProxy reports whether r comes directly from a peer whose
// X-Forwarded-For is believed (auth.trusted_proxies).
func fromForwardingProxy(cfg *config.AuthConfig, r *http.Request) bool {
	if cfg == nil {
		return false
	}
	a := remoteAddr(r)
	if !a.IsValid() {
		return false
	}
	for _, p := range cfg.TrustedProxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ClientIP returns the client address: the last X-Forwarded-For entry when
// the request comes from a forwarding proxy (auth.trusted_proxies, and that entry parses), else the
// peer address. Unknown settings never trust X-Forwarded-For.
func (s *Service) ClientIP(r *http.Request) netip.Addr {
	peer := remoteAddr(r)
	if !fromForwardingProxy(s.config(), r) {
		return peer
	}
	vals := r.Header.Values("X-Forwarded-For")
	if len(vals) == 0 {
		return peer
	}
	last := vals[len(vals)-1]
	if i := strings.LastIndexByte(last, ','); i >= 0 {
		last = last[i+1:]
	}
	a, err := netip.ParseAddr(strings.TrimSpace(last))
	if err != nil {
		return peer
	}
	return a.Unmap()
}

// secureRequest reports whether the client most likely uses HTTPS, which
// decides the cookie's Secure flag: a direct TLS connection, any
// X-Forwarded-Proto value "https", or an Origin with scheme https. The
// headers count from any peer, trusted proxy or not: a spoofed hint can only
// add Secure, which costs nothing but the spoofing client's own cookie.
func secureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	for _, v := range r.Header.Values("X-Forwarded-Proto") {
		for _, p := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(p), "https") {
				return true
			}
		}
	}
	for _, o := range r.Header.Values("Origin") {
		if u, err := url.Parse(strings.TrimSpace(o)); err == nil && strings.EqualFold(u.Scheme, "https") {
			return true
		}
	}
	return false
}
