package config

import (
	"fmt"
	"hash"
	"net/url"
)

// oauth2Fields lists the strings of a template source's oauth2 block for
// templateFields; only the credential fields and params values may take a
// secret param.
func oauth2Fields(pre string, o *rawOAuth2) []tplField {
	if o == nil {
		return nil
	}
	fields := []tplField{
		{pre + "token_url", o.TokenURL, false}, {pre + "grant", o.Grant, false},
		{pre + "client_id", o.ClientID, false}, {pre + "client_auth", o.ClientAuth, false},
		{pre + "client_secret", o.ClientSecret, true}, {pre + "client_assertion", o.ClientAssertion, true},
		{pre + "subject_token", o.SubjectToken, true}, {pre + "subject_token_type", o.SubjectTokenType, false},
		{pre + "requested_token_type", o.RequestedTokenType, false}, {pre + "assertion", o.Assertion, true},
		{pre + "scope", o.Scope, false}, {pre + "audience", o.Audience, false},
		{pre + "resource", o.Resource, false}, {pre + "ttl", o.TTL, false},
	}
	for _, k := range sortedKeys(o.Params) {
		fields = append(fields, tplField{pre + "params." + k, o.Params[k], true})
	}
	return fields
}

// oauth2SecretTexts are the oauth2 strings that may carry a secret param.
func oauth2SecretTexts(o *rawOAuth2) []string {
	if o == nil {
		return nil
	}
	texts := []string{o.ClientSecret, o.ClientAssertion, o.SubjectToken, o.Assertion}
	for _, k := range sortedKeys(o.Params) {
		texts = append(texts, o.Params[k])
	}
	return texts
}

// substOAuth2 applies sub to every string of an oauth2 block. A params entry
// whose value uses an empty param is left out, as for source headers.
func substOAuth2(o *rawOAuth2, sub func(string) string, vals map[string]string) *rawOAuth2 {
	if o == nil {
		return nil
	}
	out := &rawOAuth2{TokenURL: sub(o.TokenURL), Grant: sub(o.Grant), ClientID: sub(o.ClientID),
		ClientAuth: sub(o.ClientAuth), ClientSecret: sub(o.ClientSecret), ClientAssertion: sub(o.ClientAssertion),
		SubjectToken: sub(o.SubjectToken), SubjectTokenType: sub(o.SubjectTokenType),
		RequestedTokenType: sub(o.RequestedTokenType), Assertion: sub(o.Assertion), Scope: sub(o.Scope),
		Audience: sub(o.Audience), Resource: sub(o.Resource), TTL: sub(o.TTL),
		InsecureTLS: o.InsecureTLS, AllowHTTP: o.AllowHTTP}
	if o.Params != nil {
		out.Params = make(map[string]string, len(o.Params))
		for k, v := range o.Params {
			if emptyParamRef(v, vals) {
				continue
			}
			out.Params[k] = sub(v)
		}
	}
	return out
}

// hashOAuth2 adds the oauth2 block, as written, to an implicit source's
// name hash. Sources without oauth2 hash as before.
func hashOAuth2(h hash.Hash64, o *rawOAuth2) {
	if o == nil {
		return
	}
	fmt.Fprintf(h, "|oauth2=%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%t|%t", o.TokenURL, o.Grant, o.ClientID,
		o.ClientAuth, o.ClientSecret, o.ClientAssertion, o.SubjectToken, o.SubjectTokenType, o.RequestedTokenType,
		o.Assertion, o.Scope, o.Audience, o.Resource, o.TTL, o.InsecureTLS, o.AllowHTTP)
	for _, k := range sortedKeys(o.Params) {
		fmt.Fprintf(h, "|oauth2_p=%s=%s", k, o.Params[k])
	}
}

// checkOAuth2Destination applies the secret destination rule to the token
// endpoint of template source ln, which uses secret param secret: the
// credentials go to token_url, so it must be the dashboard user's own URL
// just like url (start with a required, non-secret url param and keep its
// scheme and host), and it must not turn off TLS checks or allow http.
func checkOAuth2Destination(t *template, ln, secret string, vals map[string]string, subst map[string]tplSource) error {
	o := t.Sources[ln].OAuth2
	if o == nil {
		return nil
	}
	pre := "sources." + ln + ".oauth2."
	switch {
	case o.InsecureTLS:
		return fmt.Errorf("%sinsecure_tls: not allowed on a source that uses secret param %q (use a source in sources.yaml)", pre, secret)
	case o.AllowHTTP:
		return fmt.Errorf("%sallow_http: not allowed on a source that uses secret param %q (use a source in sources.yaml)", pre, secret)
	}
	m := leadingParamRe.FindStringSubmatch(o.TokenURL)
	if m == nil || !t.Params[m[1]].Required || t.Params[m[1]].Secret {
		return fmt.Errorf("%stoken_url: a source that uses secret param %q must start with a required url param ({{name}})", pre, secret)
	}
	base, err := url.Parse(vals[m[1]])
	if err != nil || !isHTTPScheme(base.Scheme) || base.Host == "" {
		return fmt.Errorf("param %q must be an absolute http(s) URL", m[1])
	}
	final, err := url.Parse(subst[ln].OAuth2.TokenURL)
	if err != nil {
		return fmt.Errorf("%stoken_url: does not parse after substitution", pre)
	}
	sameScheme := asciiEqualFold(final.Scheme, base.Scheme)
	if !sameScheme || !asciiEqualFold(final.Host, base.Host) {
		return fmt.Errorf("%stoken_url: host changed by the template (%s → %s)", pre,
			hostLabel(base, !sameScheme), hostLabel(final, !sameScheme))
	}
	return nil
}
