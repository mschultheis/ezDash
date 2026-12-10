// Package oauth fetches OAuth2 access tokens for a source (the oauth2 block):
// client credentials (RFC 6749 section 4.4) with a client secret or a JWT
// client assertion (RFC 7523 section 2.2), token exchange (RFC 8693) and the
// JWT bearer grant (RFC 7523 section 2.1). The token is kept in memory only,
// renewed shortly before it expires and shared by concurrent queries; failed
// token requests back off like the login block.
package oauth

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
)

const (
	// Backoff after a failed token request: backoffMin, doubling up to
	// backoffMax (the same as a failed login).
	backoffMin = 30 * time.Second
	backoffMax = 10 * time.Minute
	// defaultLifetime is used when the answer has no expires_in and no ttl
	// is configured.
	defaultLifetime = 5 * time.Minute
	// maxSkew is how long before expiry a token is renewed at most; short
	// lifetimes renew after 90 %.
	maxSkew = 30 * time.Second
	// maxAnswer caps the token endpoint answer.
	maxAnswer = 1 << 20
	// keptValues is how many recent tokens and assertions stay in the
	// redaction list (an in-flight request may still carry an older one);
	// each is kept in its valueForms.
	keptValues    = 8
	formsPerValue = 4
	// maxDescription caps the error_description shown from the token endpoint.
	maxDescription = 120
)

// Fetcher gets access tokens for one source. It is safe for concurrent use.
type Fetcher struct {
	source   string
	cfg      config.OAuth2
	r        secrets.Resolver
	tokenURL *url.URL
	secret   string     // expanded client secret
	params   url.Values // expanded extra params
	static   []string   // expanded secrets to redact
	http     *http.Client

	// Now is the clock; tests replace it.
	Now func() time.Time

	mu        sync.Mutex // held during a token request (single flight)
	tok       string
	renewAt   time.Time
	failUntil time.Time
	fails     int
	lastErr   error
	proven    bool // a query was accepted with tok
	closed    bool

	recentMu sync.Mutex
	recent   []string // recent tokens and assertions (and encodings)

	logMu   sync.Mutex
	lastLog string
}

// New builds a Fetcher for the oauth2 block o of source name. Static secrets
// are expanded now so a bad reference fails early; the token fields
// (client_assertion, subject_token, assertion) are read on every request.
func New(name string, o *config.OAuth2, r secrets.Resolver, timeout time.Duration) (*Fetcher, error) {
	u, err := url.Parse(o.TokenURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("source %q: oauth2.token_url: invalid url", name)
	}
	f := &Fetcher{source: name, cfg: *o, r: r, tokenURL: u, params: url.Values{}, Now: time.Now}
	if f.secret, err = r.Expand(o.ClientSecret); err != nil {
		return nil, fmt.Errorf("source %q: oauth2.client_secret: %w", name, err)
	}
	f.static = append(f.static, valueForms(f.secret)...)
	f.static = append(f.static, refValues(o.ClientSecret, r)...)
	for _, k := range slices.Sorted(maps.Keys(o.Params)) {
		v, err := r.Expand(o.Params[k])
		if err != nil {
			return nil, fmt.Errorf("source %q: oauth2.params.%s: %w", name, k, err)
		}
		if strings.TrimSpace(v) == "" {
			continue // an empty param (unset optional secret) is not sent
		}
		f.params.Set(k, v)
		f.static = append(f.static, refValues(o.Params[k], r)...)
	}
	// Check the token references now: a reference to a variable that is not
	// set is a config error. A file is read on every request.
	for _, ref := range []struct{ name, v string }{
		{"client_assertion", o.ClientAssertion}, {"subject_token", o.SubjectToken}, {"assertion", o.Assertion},
	} {
		if ref.v != "" && !strings.HasPrefix(ref.v, "${file:") {
			if _, err := r.Expand(ref.v); err != nil {
				return nil, fmt.Errorf("source %q: oauth2.%s: %w", name, ref.name, err)
			}
		}
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if o.InsecureTLS {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // opt-in per source
	}
	f.http = &http.Client{
		Timeout:   timeout,
		Transport: tr,
		// Never follow redirects: the credentials would go to the target.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return f, nil
}

// valueForms returns v and its escaped forms as they show up in form bodies,
// URLs and JSON ("" for an empty value).
func valueForms(v string) []string {
	if v == "" {
		return nil
	}
	q, _ := json.Marshal(v)
	return []string{v, url.QueryEscape(v), url.PathEscape(v), string(q[1 : len(q)-1])}
}

// refValues expands each reference in s individually and returns the values
// in their escaped forms.
func refValues(s string, r secrets.Resolver) []string {
	var out []string
	for {
		i := strings.Index(s, "${")
		if i < 0 {
			return out
		}
		j := strings.IndexByte(s[i:], '}')
		if j < 0 {
			return out
		}
		if v, err := r.Expand(s[i : i+j+1]); err == nil {
			out = append(out, valueForms(v)...)
		}
		s = s[i+j+1:]
	}
}

// Secrets returns every value that must be redacted from errors, logs and
// texts: the client secret, secret params, and recent tokens and assertions.
func (f *Fetcher) Secrets() []string {
	f.recentMu.Lock()
	defer f.recentMu.Unlock()
	return slices.Concat(f.static, f.recent)
}

// keep adds values to the redaction list, keeping the last few.
func (f *Fetcher) keep(vals ...string) {
	f.recentMu.Lock()
	defer f.recentMu.Unlock()
	for _, v := range vals {
		if v == "" {
			continue
		}
		f.recent = append(f.recent, valueForms(v)...)
	}
	if n := len(f.recent) - keptValues*formsPerValue; n > 0 {
		f.recent = slices.Delete(f.recent, 0, n)
	}
}

func (f *Fetcher) redact(s string) string {
	return secrets.RedactAll(s, f.Secrets())
}

// Token returns a valid access token, requesting one if there is none or it
// is about to expire. Concurrent callers share one request; after a failed
// request (or a fresh token that was rejected), callers get that error until
// the backoff ends.
func (f *Fetcher) Token(ctx context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return "", &source.Error{Class: source.ClassLogin, Msg: "oauth2: source closed"}
	}
	now := f.Now()
	if f.tok != "" && now.Before(f.renewAt) {
		return f.tok, nil
	}
	f.tok = ""
	if now.Before(f.failUntil) {
		return "", f.lastErr
	}
	tok, lifetime, err := f.request(ctx)
	if err != nil {
		// Only answered requests back off: an unreachable token endpoint
		// has not seen the credentials, and backing off would delay recovery.
		var se *source.Error
		if errors.As(err, &se) && se.Class == source.ClassLogin && !errors.Is(err, errLocal) {
			f.backoffLocked(now, err)
		}
		return "", err
	}
	// fails is reset only once a query is accepted (Accept).
	f.tok, f.renewAt, f.proven, f.failUntil, f.lastErr = tok, now.Add(lifetime-skew(lifetime)), false, time.Time{}, nil
	return tok, nil
}

// skew is how long before the end of lifetime a token is renewed.
func skew(lifetime time.Duration) time.Duration {
	return min(maxSkew, lifetime/10)
}

func (f *Fetcher) backoffLocked(now time.Time, err error) {
	f.fails++
	f.failUntil, f.lastErr = now.Add(backoff(f.fails)), err
}

// backoff is the wait after the n-th consecutive failed request.
func backoff(n int) time.Duration {
	d := backoffMin
	for i := 1; i < n && d < backoffMax; i++ {
		d *= 2
	}
	return min(d, backoffMax)
}

// Accept records that a query with tok worked: the token is proven and the
// backoff starts over.
func (f *Fetcher) Accept(tok string) {
	f.mu.Lock()
	if f.tok == tok {
		f.proven, f.fails = true, 0
	}
	f.mu.Unlock()
}

// Reject handles a 401 (err) answered to a query with tok. If tok is still
// current it is dropped. It returns true if tok had never been accepted:
// then no new token is requested, and err is returned to callers until the
// backoff ends (the client, not the token, is the problem; requesting a
// token on every poll would only load the identity provider).
func (f *Fetcher) Reject(tok string, err error) (final bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tok != tok {
		return false
	}
	f.tok = ""
	if f.proven {
		return false
	}
	f.backoffLocked(f.Now(), err)
	return true
}

// Close drops the token; Token fails afterwards.
func (f *Fetcher) Close() {
	f.mu.Lock()
	f.tok, f.closed = "", true
	f.mu.Unlock()
}

// errLocal marks errors that happen before the token endpoint is asked (a
// token file that cannot be read): they do not back off.
var errLocal = errors.New("local")

type localError struct{ e *source.Error }

func (e localError) Error() string   { return e.e.Error() }
func (e localError) Unwrap() []error { return []error{e.e, errLocal} }

// request sends one token request and returns the token and its lifetime.
// Errors never contain the answer's token, the credentials or the host.
func (f *Fetcher) request(ctx context.Context) (string, time.Duration, error) {
	form, err := f.form()
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.tokenURL.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, errors.New("oauth2: invalid token request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if f.cfg.ClientAuth == config.ClientAuthBasic {
		// RFC 6749 section 2.3.1: both parts form-urlencoded.
		req.SetBasicAuth(url.QueryEscape(f.cfg.ClientID), url.QueryEscape(f.secret))
	}
	tr := source.TraceFrom(ctx)
	var step *source.TraceStep
	if tr != nil {
		step = &source.TraceStep{Kind: source.StepLogin, Method: req.Method, Path: f.redact(f.tokenURL.EscapedPath())}
	}
	start := time.Now()
	tok, lifetime, err := f.send(req, step)
	if step != nil {
		step.DurationMs = time.Since(start).Milliseconds()
		if err != nil {
			var se *source.Error
			if errors.As(err, &se) {
				step.ErrorClass = se.Class
			}
			step.Error = f.redact(err.Error())
		} else {
			step.Result = "access token received"
		}
		tr.Add(*step) // never the answer: it holds the token
	}
	return tok, lifetime, err
}

// form builds the token request body. The token fields are read now, so a
// rotated file (a projected Kubernetes service account token) is used.
func (f *Fetcher) form() (url.Values, error) {
	o := f.cfg
	form := url.Values{"grant_type": {o.Grant}}
	read := func(field, ref string) (string, error) {
		v, err := f.r.Expand(ref)
		if err != nil {
			return "", localError{e: &source.Error{Class: source.ClassLogin, Msg: "oauth2." + field + ": " + err.Error()}}
		}
		v = strings.TrimSpace(v)
		if v == "" {
			return "", localError{e: &source.Error{Class: source.ClassLogin, Msg: "oauth2." + field + ": empty"}}
		}
		f.keep(v)
		return v, nil
	}
	switch o.Grant {
	case config.GrantTokenExchange:
		v, err := read("subject_token", o.SubjectToken)
		if err != nil {
			return nil, err
		}
		form.Set("subject_token", v)
		form.Set("subject_token_type", o.SubjectTokenType)
		if o.RequestedTokenType != "" {
			form.Set("requested_token_type", o.RequestedTokenType)
		}
	case config.GrantJWTBearer:
		v, err := read("assertion", o.Assertion)
		if err != nil {
			return nil, err
		}
		form.Set("assertion", v)
	}
	for k, v := range map[string]string{"scope": o.Scope, "audience": o.Audience, "resource": o.Resource} {
		if v != "" {
			form.Set(k, v)
		}
	}
	for k, vs := range f.params {
		form[k] = slices.Clone(vs)
	}
	switch o.ClientAuth {
	case config.ClientAuthPost:
		form.Set("client_id", o.ClientID)
		form.Set("client_secret", f.secret)
	case config.ClientAuthJWT:
		v, err := read("client_assertion", o.ClientAssertion)
		if err != nil {
			return nil, err
		}
		form.Set("client_assertion_type", config.ClientAssertionType)
		form.Set("client_assertion", v)
		if o.ClientID != "" {
			form.Set("client_id", o.ClientID)
		}
	case config.ClientAuthNone:
		if o.ClientID != "" {
			form.Set("client_id", o.ClientID)
		}
	}
	return form, nil
}

// send performs the token request and checks the answer.
func (f *Fetcher) send(req *http.Request, step *source.TraceStep) (string, time.Duration, error) {
	resp, err := f.http.Do(req)
	if err != nil {
		return "", 0, f.transportErr(err)
	}
	defer resp.Body.Close()
	if step != nil {
		step.Status, step.ContentType = resp.StatusCode, f.redact(resp.Header.Get("Content-Type"))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return "", 0, f.transportErr(err)
	}
	f.transportOK()
	return f.answer(resp.StatusCode, data)
}

// tokenAnswer is a token endpoint answer (RFC 6749 sections 5.1 and 5.2).
type tokenAnswer struct {
	AccessToken      string          `json:"access_token"`
	TokenType        string          `json:"token_type"`
	ExpiresIn        json.RawMessage `json:"expires_in"`
	Error            string          `json:"error"`
	ErrorDescription string          `json:"error_description"`
}

// answer checks a token endpoint answer and returns the token and lifetime.
func (f *Fetcher) answer(status int, data []byte) (string, time.Duration, error) {
	path := f.tokenURL.EscapedPath()
	fail := func(msg string) (string, time.Duration, error) {
		return "", 0, &source.Error{Class: source.ClassLogin, Msg: msg, Path: path}
	}
	var a tokenAnswer
	jsonErr := json.Unmarshal(data, &a)
	if status < 200 || status > 299 {
		msg := fmt.Sprintf("oauth2 token request failed: HTTP %d", status)
		if jsonErr == nil && a.Error != "" {
			msg += " (" + f.clean(a.Error, 40)
			if a.ErrorDescription != "" {
				msg += ": " + f.clean(a.ErrorDescription, maxDescription)
			}
			msg += ")"
		}
		return fail(msg)
	}
	if len(data) > maxAnswer {
		return fail("oauth2 token answer too large")
	}
	if jsonErr != nil {
		return fail("oauth2 token answer is not JSON")
	}
	if a.AccessToken == "" {
		return fail("oauth2 token answer has no access_token")
	}
	f.keep(a.AccessToken)
	switch strings.ToLower(a.TokenType) {
	case "bearer", "", "n_a":
	default:
		return fail("oauth2 token type " + strconv.Quote(f.clean(a.TokenType, 20)) + " is not supported (only Bearer)")
	}
	lifetime := defaultLifetime
	if secs, ok := expiresIn(a.ExpiresIn); ok {
		lifetime = time.Duration(secs) * time.Second
	}
	if f.cfg.TTL > 0 && (lifetime > f.cfg.TTL || !hasExpiry(a.ExpiresIn)) {
		lifetime = f.cfg.TTL
	}
	return a.AccessToken, lifetime, nil
}

// expiresIn reads expires_in, a number or (seen in the wild) a numeric string.
func expiresIn(raw json.RawMessage) (int64, bool) {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n < 1 || n > 1e9 {
		return 0, false
	}
	return int64(n), true
}

func hasExpiry(raw json.RawMessage) bool {
	_, ok := expiresIn(raw)
	return ok
}

// clean makes text from the token endpoint safe to show: redacted, without
// control characters, cut to n runes.
func (f *Fetcher) clean(s string, n int) string {
	s = f.redact(strings.TrimSpace(s))
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > n {
		s = string(r[:n]) + "…"
	}
	return s
}

// transportErr turns a transport error (whose text has the full URL) into a
// short generic phrase; the redacted error is logged when the phrase changes.
func (f *Fetcher) transportErr(err error) error {
	e := source.ClassifyTransport(err)
	e.Msg = "oauth2 token endpoint: " + e.Msg
	e.Path = f.tokenURL.EscapedPath()
	f.logMu.Lock()
	if e.Msg != f.lastLog && !errors.Is(err, context.Canceled) {
		f.lastLog = e.Msg
		slog.Warn("oauth2 token request failed", "source", f.source, "err", f.redact(err.Error()))
	}
	f.logMu.Unlock()
	return e
}

func (f *Fetcher) transportOK() {
	f.logMu.Lock()
	f.lastLog = ""
	f.logMu.Unlock()
}
