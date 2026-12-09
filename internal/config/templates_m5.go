package config

import (
	"errors"
	"fmt"
	"hash"
	"net/url"
	"regexp"
	"strings"

	"github.com/mschultheis/ezdash/internal/secrets"
)

// tplBinding is a value or series entry of a template tile. Only templates
// know when:, so dashboard.yaml keeps rejecting it as an unknown field.
type tplBinding struct {
	rawBinding `yaml:",inline"`
	When       string `yaml:"when"`
}

// leadingParamRe matches a url that starts with a {{param}} placeholder.
var leadingParamRe = regexp.MustCompile(`^\{\{\s*([a-z_][a-z0-9_]*)\s*\}\}`)

// checkHostHeaders rejects a Host header in any template source: the
// target host is the user's URL, a template may not redirect it.
func checkHostHeaders(t *template) error {
	for _, ln := range sortedKeys(t.Sources) {
		for _, h := range sortedKeys(t.Sources[ln].Headers) {
			if strings.EqualFold(h, "Host") {
				return fmt.Errorf("sources.%s.headers.%s: templates may not set the Host header", ln, h)
			}
		}
	}
	return nil
}

// secretParamsIn returns the secret params a template source inserts
// anywhere (url, token, header values, body, basic_auth), sorted.
func secretParamsIn(t *template, s tplSource) []string {
	texts := []string{s.URL, s.Token, s.Body}
	for _, h := range sortedKeys(s.Headers) {
		texts = append(texts, s.Headers[h])
	}
	if s.BasicAuth != nil {
		texts = append(texts, s.BasicAuth.User, s.BasicAuth.Password)
	}
	used := map[string]bool{}
	for _, v := range texts {
		for _, m := range placeholderRe.FindAllStringSubmatch(v, -1) {
			if p, ok := t.Params[m[1]]; ok && p.Secret {
				used[m[1]] = true
			}
		}
	}
	return sortedKeys(used)
}

// checkSecretDestinations enforces that a secret param only goes to the URL
// the dashboard user gave: a source that uses one must have a url starting
// with {{p}}, p a required non-secret param whose value is an absolute
// http(s) URL, and the substituted url (secret params still as their
// ${...} references) must keep the scheme and host:port of that value.
// subst holds the substituted sources by local name. Errors never contain
// param values other than the user's scheme and host.
func checkSecretDestinations(t *template, vals map[string]string, subst map[string]tplSource) error {
	for _, ln := range sortedKeys(t.Sources) {
		ts := t.Sources[ln]
		secret := secretParamsIn(t, ts)
		if len(secret) == 0 {
			continue
		}
		if ts.InsecureTLS {
			return fmt.Errorf("sources.%s.insecure_tls: not allowed on a source that uses secret param %q (use a source in sources.yaml for self-signed certificates)", ln, secret[0])
		}
		pre := "sources." + ln + ".url: "
		m := leadingParamRe.FindStringSubmatch(ts.URL)
		if m == nil || !t.Params[m[1]].Required || t.Params[m[1]].Secret {
			return fmt.Errorf("%sa source that uses secret param %q must start with a required url param ({{name}})", pre, secret[0])
		}
		base, err := url.Parse(vals[m[1]])
		if err != nil || !isHTTPScheme(base.Scheme) || base.Host == "" {
			return fmt.Errorf("param %q must be an absolute http(s) URL", m[1])
		}
		final, err := url.Parse(subst[ln].URL)
		if err != nil {
			return errors.New(pre + "url does not parse after substitution")
		}
		sameScheme := asciiEqualFold(final.Scheme, base.Scheme)
		if !sameScheme || !asciiEqualFold(final.Host, base.Host) {
			return fmt.Errorf("%surl host changed by the template (%s → %s)", pre,
				hostLabel(base, !sameScheme), hostLabel(final, !sameScheme))
		}
	}
	return nil
}

func isHTTPScheme(s string) bool {
	return asciiEqualFold(s, "http") || asciiEqualFold(s, "https")
}

// asciiEqualFold compares byte-wise, folding only ASCII A-Z. Unlike
// strings.EqualFold it does not treat e.g. the Kelvin sign (U+212A) as "k".
func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if lowerASCII(a[i]) != lowerASCII(b[i]) {
			return false
		}
	}
	return true
}

func lowerASCII(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// hostLabel is host:port of u for error messages, with the scheme if the
// schemes differ. It never contains userinfo, path or query.
func hostLabel(u *url.URL, withScheme bool) string {
	if withScheme {
		return u.Scheme + "://" + u.Host
	}
	return u.Host
}

// checkWhenLeft fails if the template tile had bindings and when: disabled
// all of them.
func checkWhenLeft(tt tplTile, out rawTile) error {
	if len(tt.Values)+len(tt.Series) > 0 && len(out.Values)+len(out.Series) == 0 {
		return errors.New("every value is disabled by when")
	}
	return nil
}

// implicitHTTP validates the http fields of a substituted template source
// like sources.yaml does and returns them for SourceConfig.HTTP.
func implicitHTTP(s tplSource, r secrets.Resolver) (HTTPOptions, error) {
	m := rawSourceM2{Method: s.Method, Body: s.Body, InsecureTLS: s.InsecureTLS}
	if s.Type != "http" {
		return HTTPOptions{}, m.reject(s.Type, "method", "body", "insecure_tls")
	}
	var sc SourceConfig
	if err := checkHTTPSource(&sc, m, r); err != nil {
		return HTTPOptions{}, err
	}
	return sc.HTTP, nil
}

// hashHTTP adds the http fields to an implicit source's name hash. Sources
// without them hash as before, so their names (and history) stay stable.
func hashHTTP(h hash.Hash64, s tplSource) {
	if s.Method != "" || s.Body != "" || s.InsecureTLS {
		fmt.Fprintf(h, "|method=%s|body=%s|insecure_tls=%t", s.Method, s.Body, s.InsecureTLS)
	}
}

// hashBasicAuth adds basic_auth, as written, to an implicit source's name hash.
func hashBasicAuth(h hash.Hash64, s tplSource) {
	if s.BasicAuth != nil {
		fmt.Fprintf(h, "|basic_user=%s|basic_password=%s", s.BasicAuth.User, s.BasicAuth.Password)
	}
}
