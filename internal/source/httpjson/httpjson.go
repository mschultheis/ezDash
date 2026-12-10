// Package httpjson implements the generic "http" source: it fetches a JSON
// (or Prometheus text) document over HTTP and selects values from it with the jsonpath language.
package httpjson

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/jsonpath"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/oauth"
)

const defaultTimeout = 10 * time.Second

// maxBody caps the response size read from a source.
const maxBody = 4 << 20

// Client queries one HTTP JSON endpoint.
type Client struct {
	name    string
	base    *url.URL
	method  string
	format  string // "" or "json", "prometheus"
	body    string
	headers map[string]string
	basic   *basicCreds
	secrets []string // expanded values to redact from errors and texts
	http    *http.Client
	shared  *source.Shared[any]
	now     func() time.Time

	login *login         // nil = no login step
	oauth *oauth.Fetcher // nil = no oauth2 block
	sess  session
	sidMu sync.Mutex
	sids  []string // recent session ids (and encodings), redacted like secrets
	// logouts tracks background logouts of dropped or expired sessions.
	logouts sync.WaitGroup

	logMu   sync.Mutex
	lastLog string // short text of the last logged transport error

	exprMu sync.Mutex
	exprs  map[string]*jsonpath.Expr
}

// New builds a Client. URL, header and body values are expanded immediately so
// that bad secret references fail early (errors name only the reference).
func New(cfg config.SourceConfig, r secrets.Resolver) (*Client, error) {
	raw, err := r.Expand(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("source %q: url: %w", cfg.Name, err)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("source %q: invalid url", cfg.Name)
	}
	c := &Client{
		name: cfg.Name, base: u, headers: map[string]string{},
		method: cfg.HTTP.Method, format: cfg.HTTP.Format, exprs: map[string]*jsonpath.Expr{}, now: time.Now,
	}
	if c.method == "" {
		c.method = http.MethodGet
	}
	if u.User != nil {
		c.secrets = append(c.secrets, u.User.Username())
		if pw, ok := u.User.Password(); ok {
			c.secrets = append(c.secrets, pw)
		}
	}
	c.secrets = append(c.secrets, secretValues(cfg.URL, r)...)
	for k, v := range cfg.Headers {
		ev, err := r.Expand(v)
		if err != nil {
			return nil, fmt.Errorf("source %q: header %s: %w", cfg.Name, k, err)
		}
		if strings.TrimSpace(ev) == "" {
			continue // an empty header (unset optional secret) is not sent
		}
		c.headers[k] = ev
		c.secrets = append(c.secrets, secretValues(v, r)...)
	}
	basic, redact, err := expandBasicAuth(cfg.BasicAuth, r)
	if err != nil {
		return nil, fmt.Errorf("source %q: %w", cfg.Name, err)
	}
	c.basic = basic
	c.secrets = append(c.secrets, redact...)
	c.login, redact, err = newLogin(cfg.Login, r)
	if err != nil {
		return nil, fmt.Errorf("source %q: %w", cfg.Name, err)
	}
	c.secrets = append(c.secrets, redact...)
	if cfg.HTTP.Body != "" {
		c.body, err = expandBody(cfg.HTTP.Body, headerValue(cfg.Headers, "Content-Type"), r)
		if err != nil {
			return nil, fmt.Errorf("source %q: body: %w", cfg.Name, err)
		}
		c.secrets = append(c.secrets, secretValues(cfg.HTTP.Body, r)...)
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if cfg.OAuth2 != nil {
		if c.oauth, err = oauth.New(cfg.Name, cfg.OAuth2, r, timeout); err != nil {
			return nil, err
		}
	}
	c.http = &http.Client{
		Timeout: timeout,
		// Never follow redirects: custom headers (API keys) would be
		// forwarded to the redirect target.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if cfg.HTTP.InsecureTLS {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // opt-in per source
		c.http.Transport = tr
	}
	c.shared = source.NewShared(source.DefaultReuse, time.Now, c.fetch)
	return c, nil
}

var refPattern = regexp.MustCompile(`\$\{[^}]*\}`)

// secretValues expands each reference in s individually and returns the
// values plus their percent-encoded forms (url.Error re-encodes URLs; a URL
// path keeps some characters such as @ and & literal).
func secretValues(s string, r secrets.Resolver) []string {
	var out []string
	for _, ref := range refPattern.FindAllString(s, -1) {
		v, err := r.Expand(ref)
		if err != nil || v == "" {
			continue
		}
		out = append(out, v, url.QueryEscape(v), url.PathEscape(v), (&url.URL{Path: v}).EscapedPath(),
			jsonEscape(v))
	}
	return out
}

func (c *Client) redact(s string) string {
	if c.login == nil && c.oauth == nil {
		return secrets.Redact(s, c.secrets...)
	}
	return secrets.Redact(s, c.dynamicSecrets()...)
}

// dynamicSecrets are the static secrets plus the session ids or access
// tokens (and token files) seen so far.
func (c *Client) dynamicSecrets() []string {
	if c.oauth != nil {
		return slices.Concat(c.secrets, c.oauth.Secrets())
	}
	return slices.Concat(c.secrets, c.sessionIDs())
}

// transportErr turns a transport-level error (whose text contains the full
// request URL) into a short generic phrase that is safe to show to viewers.
// The full redacted error is logged whenever the short phrase changes.
func (c *Client) transportErr(err error) error {
	e := source.ClassifyTransport(err)
	short := e.Msg
	c.logMu.Lock()
	// A canceled request (viewer gone, config reload) is not a failure.
	if short != c.lastLog && !errors.Is(err, context.Canceled) {
		c.lastLog = short
		slog.Warn("source request failed", "source", c.name, "err", c.redact(err.Error()))
	}
	c.logMu.Unlock()
	return e
}

func (c *Client) transportOK() {
	c.logMu.Lock()
	c.lastLog = ""
	c.logMu.Unlock()
}

// fetch downloads and decodes the document at key (relative path + query,
// "" for the base URL), logging in first if the source has a login step.
func (c *Client) fetch(ctx context.Context, key string) (any, error) {
	switch {
	case c.login != nil:
		return c.fetchWithLogin(ctx, key)
	case c.oauth != nil:
		return c.fetchWithOAuth(ctx, key)
	}
	return c.fetchOnce(ctx, key, "")
}

// fetchOnce sends one query request with credential sid ("" = none): the
// session id of a login, or the access token of an oauth2 block.
func (c *Client) fetchOnce(ctx context.Context, key, sid string) (any, error) {
	u, rel, err := c.resolve(key) // rel: query-free path for errors
	if err != nil {
		return nil, err
	}
	if c.login != nil {
		c.withSession(u, sid)
	}
	var body io.Reader
	if c.body != "" {
		body = strings.NewReader(c.body)
	}
	req, err := http.NewRequestWithContext(ctx, c.method, u.String(), body)
	if err != nil {
		return nil, errors.New("http: invalid request")
	}
	if c.format == "prometheus" {
		req.Header.Set("Accept", "text/plain")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	if c.body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	c.basic.apply(req)
	if c.login != nil {
		c.setSession(req, sid)
	}
	if c.oauth != nil && sid != "" {
		req.Header.Set("Authorization", "Bearer "+sid)
	}
	tr := source.TraceFrom(ctx)
	step := c.newStep(tr, source.StepRequest, req)
	status, data, err := c.do(req, step)
	var doc any
	if err == nil {
		doc, err = c.decodeAnswer(status, data, rel)
	}
	if step != nil {
		i := c.record(tr, step, err, data)
		if err == nil {
			tr.KeepBody(c.bodyKey(key), i, c.excerpt(data))
		}
	}
	return doc, err
}

// decodeAnswer checks the status of a query answer and decodes its body.
// rel is the query-free path for errors.
func (c *Client) decodeAnswer(status int, data []byte, rel string) (any, error) {
	if status < 200 || status > 299 {
		return nil, source.ClassifyStatus(status, rel)
	}
	if len(data) > maxBody {
		return nil, &source.Error{Class: source.ClassFormat, Msg: "http: response too large", Path: rel}
	}
	if c.format == "prometheus" {
		doc, err := parsePromText(data)
		if err != nil {
			// The text is not echoed: it may come from a login page or hold secrets.
			return nil, &source.Error{Class: source.ClassFormat, Msg: "answer is not Prometheus text (" + err.Error() + ")", Path: rel}
		}
		return doc, nil
	}
	doc, ok := decodeJSON(data)
	if !ok {
		return nil, withPath(source.FormatError(data), rel)
	}
	return doc, nil
}

// do sends req and reads at most maxBody+1 bytes of the answer. Transport
// errors are classified and logged (redacted). A non-nil step gets the
// duration, status and content type.
func (c *Client) do(req *http.Request, step *source.TraceStep) (int, []byte, error) {
	if step != nil {
		start := time.Now()
		defer func() { step.DurationMs = time.Since(start).Milliseconds() }()
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, c.transportErr(err)
	}
	defer resp.Body.Close()
	if step != nil {
		step.Status, step.ContentType = resp.StatusCode, c.redactAll(resp.Header.Get("Content-Type"))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return 0, nil, c.transportErr(err)
	}
	c.transportOK()
	return resp.StatusCode, data, nil
}

// newStep returns the trace step of kind for req, or nil without a trace.
// The path is the request path without host or query string, redacted.
func (c *Client) newStep(tr *source.Trace, kind string, req *http.Request) *source.TraceStep {
	if tr == nil {
		return nil
	}
	return &source.TraceStep{Kind: kind, Method: req.Method, Path: c.redactAll(req.URL.EscapedPath())}
}

// record adds step to tr with the class and redacted message of err and
// returns its index. For a format error the start of body (the answer) is
// attached, redacted.
func (c *Client) record(tr *source.Trace, step *source.TraceStep, err error, body []byte) int {
	if err != nil {
		var se *source.Error
		if errors.As(err, &se) {
			step.ErrorClass = se.Class
		}
		step.Error = c.redactAll(err.Error())
		if step.ErrorClass == source.ClassFormat && body != nil {
			step.Body = c.excerpt(body)
		}
	}
	return tr.Add(*step)
}

// excerpt is the redacted start of an answer for a trace step.
func (c *Client) excerpt(body []byte) string { return source.Excerpt(body, c.redactAll) }

// redactAll is redact that also matches secrets and session ids in their
// escaped forms (percent-encoded, JSON, quoted). Every string of a trace
// step passes through it.
func (c *Client) redactAll(s string) string {
	return c.redact(secrets.RedactAll(s, c.dynamicSecrets()))
}

// bodyKey is the trace key of the answer to the query request for key.
func (c *Client) bodyKey(key string) string { return c.name + "\x00" + key }

// decodeJSON decodes exactly one JSON document.
func decodeJSON(data []byte) (any, bool) {
	var doc any
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&doc); err != nil {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false
	}
	return doc, true
}

func withPath(e *source.Error, path string) *source.Error {
	e.Path = path
	return e
}

// splitQuery separates the optional leading "/path?query" from the expression.
func splitQuery(q string) (path, expr string) {
	q = strings.TrimSpace(q)
	if strings.HasPrefix(q, "/") {
		path, expr, _ = strings.Cut(q, " ")
		return path, strings.TrimSpace(expr)
	}
	return "", q
}

func (c *Client) parse(expr string) (*jsonpath.Expr, error) {
	c.exprMu.Lock()
	defer c.exprMu.Unlock()
	if e, ok := c.exprs[expr]; ok {
		return e, nil
	}
	e, err := jsonpath.Parse(expr)
	if err != nil {
		return nil, err
	}
	if len(c.exprs) >= 256 {
		clear(c.exprs)
	}
	c.exprs[expr] = e
	return e, nil
}

// numericString mirrors the jsonpath rule: plain decimal/exponent notation only.
func numericString(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.Trim(s, "+-.eE0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

// Query implements source.Querier. The query is "[/path?query] expression".
func (c *Client) Query(ctx context.Context, query string) (source.Result, error) {
	path, exprText := splitQuery(query)
	if exprText == "" {
		return source.Result{}, errors.New("http: query needs a path expression")
	}
	expr, err := c.parse(exprText)
	if err != nil {
		return source.Result{}, err
	}
	doc, err := c.shared.Get(ctx, path)
	if err != nil {
		return source.Result{}, err
	}
	matches, err := expr.Eval(doc)
	if err != nil {
		return source.Result{}, err
	}
	if len(matches) == 0 && expr.Single() {
		source.TraceFrom(ctx).UseBody(c.bodyKey(path))
		return source.Result{}, source.NoValue(c.redact(exprText), path)
	}
	res := source.Result{Samples: make([]source.Sample, 0, len(matches))}
	texts := make([]string, len(matches))
	anyText := false
	for i, m := range matches {
		labels := make(map[string]string, len(m.Labels))
		for k, v := range m.Labels {
			labels[k] = c.redact(v)
		}
		s := source.Sample{Labels: labels}
		switch v := m.Value.(type) {
		case nil:
		case float64:
			s.Value = &v
		case bool:
			f := 0.0
			if v {
				f = 1
			}
			s.Value = &f
		case string:
			if f, ok := numericString(v); ok {
				s.Value = &f
			} else {
				texts[i] = c.redact(v)
				anyText = true
			}
		default:
			return source.Result{}, fmt.Errorf("value at %s is not a scalar", exprText)
		}
		res.Samples = append(res.Samples, s)
	}
	if anyText {
		res.Texts = texts
	}
	return res, nil
}

// Instant implements source.Instant.
func (c *Client) Instant(ctx context.Context, query string) ([]source.Sample, error) {
	res, err := c.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	return res.Samples, nil
}
