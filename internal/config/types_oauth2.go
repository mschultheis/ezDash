package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
)

// OAuth2 grant types (RFC 6749, RFC 8693, RFC 7523).
const (
	GrantClientCredentials = "client_credentials"
	GrantTokenExchange     = "urn:ietf:params:oauth:grant-type:token-exchange"
	GrantJWTBearer         = "urn:ietf:params:oauth:grant-type:jwt-bearer"
)

// OAuth2 client authentication methods at the token endpoint.
const (
	ClientAuthBasic = "basic" // client_secret_basic (RFC 6749 2.3.1)
	ClientAuthPost  = "post"  // client_secret_post
	ClientAuthJWT   = "jwt"   // client_assertion (RFC 7523 section 2.2)
	ClientAuthNone  = "none"  // client_id only (public client)
)

// Default token types and client assertion type.
const (
	TokenTypeJWT        = "urn:ietf:params:oauth:token-type:jwt"
	ClientAssertionType = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"
)

// OAuth2 is the oauth2 block of an http or influxdb source: before the first
// query (and when the token is about to expire or was rejected) ezDash
// fetches an access token from TokenURL and sends it as
// "Authorization: Bearer <token>". Every field is checked; ClientSecret,
// ClientAssertion, SubjectToken, Assertion and Params values are unexpanded
// (ClientAssertion, SubjectToken and Assertion are one secret reference
// each, re-read on every token request so rotated files are picked up).
type OAuth2 struct {
	TokenURL string
	Grant    string // one of the Grant* constants
	ClientID string
	// ClientAuth is one of the ClientAuth* constants (default applied).
	ClientAuth         string
	ClientSecret       string
	ClientAssertion    string
	SubjectToken       string
	SubjectTokenType   string // token exchange only; default TokenTypeJWT
	RequestedTokenType string // token exchange only
	Assertion          string // jwt-bearer grant only
	Scope              string
	Audience           string
	Resource           string
	Params             map[string]string
	TTL                time.Duration // 0 = expires_in of the answer
	InsecureTLS        bool
	AllowHTTP          bool
}

// rawOAuth2 is the oauth2 block as written in sources.yaml or a template.
type rawOAuth2 struct {
	TokenURL           string            `yaml:"token_url"`
	Grant              string            `yaml:"grant"`
	ClientID           string            `yaml:"client_id"`
	ClientAuth         string            `yaml:"client_auth"`
	ClientSecret       string            `yaml:"client_secret"`
	ClientAssertion    string            `yaml:"client_assertion"`
	SubjectToken       string            `yaml:"subject_token"`
	SubjectTokenType   string            `yaml:"subject_token_type"`
	RequestedTokenType string            `yaml:"requested_token_type"`
	Assertion          string            `yaml:"assertion"`
	Scope              string            `yaml:"scope"`
	Audience           string            `yaml:"audience"`
	Resource           string            `yaml:"resource"`
	Params             map[string]string `yaml:"params"`
	TTL                string            `yaml:"ttl"`
	InsecureTLS        bool              `yaml:"insecure_tls"`
	AllowHTTP          bool              `yaml:"allow_http"`
}

// grantNames maps the accepted spellings of grant to the grant type.
var grantNames = map[string]string{
	"":                     GrantClientCredentials,
	GrantClientCredentials: GrantClientCredentials,
	"token_exchange":       GrantTokenExchange,
	GrantTokenExchange:     GrantTokenExchange,
	"jwt_bearer":           GrantJWTBearer,
	GrantJWTBearer:         GrantJWTBearer,
}

// reservedParams are the form parameters ezDash sets itself; params may not
// override them.
var reservedParams = map[string]bool{
	"grant_type": true, "client_id": true, "client_secret": true, "client_assertion": true,
	"client_assertion_type": true, "subject_token": true, "subject_token_type": true,
	"requested_token_type": true, "assertion": true, "scope": true, "audience": true,
	"resource": true, "actor_token": true, "actor_token_type": true,
	"refresh_token": true, "code": true, "redirect_uri": true,
}

// buildOAuth2 validates the oauth2 block of a source of type typ (with its
// unexpanded headers, token, basic_auth and login) and returns it with
// defaults applied (nil if o is nil). Errors never contain secret values.
func buildOAuth2(typ string, o *rawOAuth2, headers map[string]string, token string, ba *BasicAuth,
	login *rawLogin, r secrets.Resolver) (*OAuth2, error) {
	if o == nil {
		return nil, nil
	}
	if typ != "http" && typ != "influxdb" {
		return nil, fmt.Errorf("oauth2: not allowed for type %s", typ)
	}
	switch {
	case ba != nil:
		return nil, errors.New("oauth2: cannot be combined with basic_auth")
	case login != nil:
		return nil, errors.New("oauth2: cannot be combined with login")
	case token != "":
		return nil, errors.New("oauth2: cannot be combined with token")
	}
	for h := range headers {
		if strings.EqualFold(h, "Authorization") {
			return nil, errors.New("oauth2: cannot be combined with an Authorization header")
		}
	}
	if err := checkTokenURL(o.TokenURL, o.AllowHTTP); err != nil {
		return nil, err
	}
	grant, ok := grantNames[o.Grant]
	if !ok {
		return nil, errors.New("oauth2.grant: must be client_credentials, token_exchange or jwt_bearer")
	}
	out := &OAuth2{TokenURL: o.TokenURL, Grant: grant, ClientID: o.ClientID, ClientAuth: o.ClientAuth,
		ClientSecret: o.ClientSecret, ClientAssertion: o.ClientAssertion, SubjectToken: o.SubjectToken,
		SubjectTokenType: o.SubjectTokenType, RequestedTokenType: o.RequestedTokenType, Assertion: o.Assertion,
		Scope: o.Scope, Audience: o.Audience, Resource: o.Resource, Params: o.Params,
		InsecureTLS: o.InsecureTLS, AllowHTTP: o.AllowHTTP}
	if err := checkOAuth2Grant(out); err != nil {
		return nil, err
	}
	if err := checkOAuth2Client(out); err != nil {
		return nil, err
	}
	if err := checkOAuth2Refs(out, r); err != nil {
		return nil, err
	}
	var err error
	if out.TTL, err = parseDur(o.TTL, 0); err != nil {
		return nil, fmt.Errorf("oauth2.ttl: %w", err)
	}
	if out.TTL != 0 && out.TTL < 10*time.Second {
		return nil, errors.New("oauth2.ttl: at least 10s")
	}
	return out, nil
}

// checkTokenURL requires an absolute https URL without userinfo or secret
// references; http only for a loopback host or with allow_http.
func checkTokenURL(raw string, allowHTTP bool) error {
	if raw == "" {
		return errors.New("oauth2.token_url: required")
	}
	if strings.Contains(raw, "${") {
		return errors.New("oauth2.token_url: secret references are not allowed")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Opaque != "" {
		return errors.New("oauth2.token_url: must be an absolute URL")
	}
	if u.User != nil {
		return errors.New("oauth2.token_url: must not contain user info (use client_id and client_secret)")
	}
	if u.Fragment != "" {
		return errors.New("oauth2.token_url: must not contain a fragment")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if !allowHTTP && !isLoopbackHost(u.Hostname()) {
			return errors.New("oauth2.token_url: must be https (http only for localhost or with allow_http: true)")
		}
	default:
		return errors.New("oauth2.token_url: must be an http(s) URL")
	}
	return nil
}

// isLoopbackHost reports whether host is localhost or a loopback IP.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// checkOAuth2Grant checks the grant-specific fields and applies defaults.
func checkOAuth2Grant(o *OAuth2) error {
	te := o.Grant == GrantTokenExchange
	switch {
	case te && o.SubjectToken == "":
		return errors.New("oauth2.subject_token: required for grant token_exchange")
	case !te && o.SubjectToken != "":
		return errors.New("oauth2.subject_token: only for grant token_exchange")
	case !te && (o.SubjectTokenType != "" || o.RequestedTokenType != ""):
		return errors.New("oauth2.subject_token_type, requested_token_type: only for grant token_exchange")
	case o.Grant == GrantJWTBearer && o.Assertion == "":
		return errors.New("oauth2.assertion: required for grant jwt_bearer")
	case o.Grant != GrantJWTBearer && o.Assertion != "":
		return errors.New("oauth2.assertion: only for grant jwt_bearer")
	}
	if te && o.SubjectTokenType == "" {
		o.SubjectTokenType = TokenTypeJWT
	}
	for k := range o.Params {
		if k == "" || reservedParams[k] {
			return fmt.Errorf("oauth2.params: %q is set by ezDash itself", k)
		}
		if strings.Contains(k, "${") {
			return errors.New("oauth2.params: secret references are not allowed in names")
		}
	}
	for _, f := range []struct{ name, v string }{
		{"client_id", o.ClientID}, {"scope", o.Scope}, {"audience", o.Audience}, {"resource", o.Resource},
		{"subject_token_type", o.SubjectTokenType}, {"requested_token_type", o.RequestedTokenType},
	} {
		if strings.Contains(f.v, "${") {
			return fmt.Errorf("oauth2.%s: secret references are not allowed", f.name)
		}
	}
	return nil
}

// checkOAuth2Client checks the client authentication and applies its
// default: jwt with a client_assertion, basic with a client_secret, else none.
func checkOAuth2Client(o *OAuth2) error {
	if o.ClientSecret != "" && o.ClientAssertion != "" {
		return errors.New("oauth2: set client_secret or client_assertion, not both")
	}
	if o.ClientAuth == "" {
		switch {
		case o.ClientAssertion != "":
			o.ClientAuth = ClientAuthJWT
		case o.ClientSecret != "":
			o.ClientAuth = ClientAuthBasic
		default:
			o.ClientAuth = ClientAuthNone
		}
	}
	switch o.ClientAuth {
	case ClientAuthBasic, ClientAuthPost:
		if o.ClientID == "" || o.ClientSecret == "" {
			return fmt.Errorf("oauth2.client_auth %s: client_id and client_secret required", o.ClientAuth)
		}
	case ClientAuthJWT:
		if o.ClientAssertion == "" {
			return errors.New("oauth2.client_auth jwt: client_assertion required")
		}
	case ClientAuthNone:
		if o.ClientSecret != "" || o.ClientAssertion != "" {
			return errors.New("oauth2.client_auth none: client_secret and client_assertion are not sent")
		}
		if o.ClientID == "" && o.Grant == GrantClientCredentials {
			return errors.New("oauth2.client_id: required")
		}
	default:
		return errors.New("oauth2.client_auth: must be basic, post, jwt or none")
	}
	return nil
}

// checkOAuth2Refs checks the secret references. The token fields must be
// exactly one reference each: a literal token would expire in the config.
func checkOAuth2Refs(o *OAuth2, r secrets.Resolver) error {
	if err := r.Check(o.ClientSecret); err != nil {
		return fmt.Errorf("oauth2.client_secret: %w", err)
	}
	for _, f := range []struct{ name, v string }{
		{"client_assertion", o.ClientAssertion}, {"subject_token", o.SubjectToken}, {"assertion", o.Assertion},
	} {
		if f.v == "" {
			continue
		}
		if !tokenRef.MatchString(f.v) || r.Check(f.v) != nil {
			return fmt.Errorf("oauth2.%s: only a secret reference like ${file:/secrets/token} is allowed", f.name)
		}
	}
	for _, k := range sortedKeys(o.Params) {
		if err := r.Check(o.Params[k]); err != nil {
			return fmt.Errorf("oauth2.params.%s: %w", k, err)
		}
	}
	return nil
}
