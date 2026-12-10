// Package httpsrc is the shared HTTP plumbing for API-based sources (zabbix,
// netdata, influxdb): secret expansion, no redirects, bounded bodies and short,
// secret-free transport errors.
package httpsrc

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/oauth"
)

const defaultTimeout = 10 * time.Second

// maxBody caps the response size read from a source.
const maxBody = 32 << 20

// Client talks to one HTTP API source.
type Client struct {
	Kind string // error prefix, e.g. "zabbix"
	Name string
	Base *url.URL

	headers map[string]string
	token   string
	secrets []string // expanded values to redact from errors
	http    *http.Client
	oauth   *oauth.Fetcher // nil = no oauth2 block

	logMu   sync.Mutex
	lastLog string // short text of the last logged transport error
}

// New builds a Client. URL, headers and token are expanded immediately so
// bad secret references fail early (errors name only the reference).
func New(kind string, cfg config.SourceConfig, r secrets.Resolver) (*Client, error) {
	raw, err := r.Expand(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("source %q: url: %w", cfg.Name, err)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("source %q: invalid url", cfg.Name)
	}
	c := &Client{Kind: kind, Name: cfg.Name, Base: u, headers: map[string]string{}}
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
	if cfg.Token != "" {
		tok, err := r.Expand(cfg.Token)
		if err != nil {
			return nil, fmt.Errorf("source %q: token: %w", cfg.Name, err)
		}
		c.token = tok
		c.secrets = append(c.secrets, secretValues(cfg.Token, r)...)
	}
	if ba := cfg.BasicAuth; ba != nil {
		user, err := r.Expand(ba.User)
		if err != nil {
			return nil, fmt.Errorf("source %q: basic_auth.user: %w", cfg.Name, err)
		}
		pw, err := r.Expand(ba.Password)
		if err != nil {
			return nil, fmt.Errorf("source %q: basic_auth.password: %w", cfg.Name, err)
		}
		c.headers["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pw))
		for _, v := range []string{user, pw} {
			if v != "" {
				c.secrets = append(c.secrets, v)
			}
		}
		c.secrets = append(c.secrets, secretValues(ba.User, r)...)
		c.secrets = append(c.secrets, secretValues(ba.Password, r)...)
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
		// Never follow redirects: custom headers and tokens would be
		// forwarded to the redirect target.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c, nil
}

var refPattern = regexp.MustCompile(`\$\{[^}]*\}`)

// secretValues expands each reference in s individually and returns the
// values plus their percent-encoded forms (url.Error re-encodes URLs).
func secretValues(s string, r secrets.Resolver) []string {
	var out []string
	for _, ref := range refPattern.FindAllString(s, -1) {
		v, err := r.Expand(ref)
		if err != nil || v == "" {
			continue
		}
		out = append(out, v, url.QueryEscape(v), url.PathEscape(v))
	}
	return out
}

// Token returns the expanded token (empty if none is configured).
func (c *Client) Token() string { return c.token }

// Redact removes all known secret values from err's text.
func (c *Client) Redact(err error) error {
	if c.oauth != nil {
		return errors.New(secrets.RedactAll(err.Error(), append(c.oauth.Secrets(), c.secrets...)))
	}
	return errors.New(secrets.Redact(err.Error(), c.secrets...))
}

// Do performs one request. Configured headers are set first, then hdr
// overrides them. Any HTTP status is returned as-is (callers decide); only
// transport and read failures yield an error. With an oauth2 block the
// request carries the access token; a 401 to a token that has worked before
// is retried once with a new token.
func (c *Client) Do(ctx context.Context, method string, u *url.URL, body []byte, hdr http.Header) (int, []byte, error) {
	if c.oauth == nil {
		return c.do(ctx, method, u, body, hdr, "")
	}
	tok, err := c.oauth.Token(ctx)
	if err != nil {
		return 0, nil, err
	}
	status, data, err := c.do(ctx, method, u, body, hdr, tok)
	if err != nil || status != http.StatusUnauthorized {
		if err == nil && status >= 200 && status <= 299 {
			c.oauth.Accept(tok)
		}
		return status, data, err
	}
	if c.oauth.Reject(tok, source.ClassifyStatus(status, u.Path)) {
		return status, data, nil
	}
	if tok, err = c.oauth.Token(ctx); err != nil {
		return 0, nil, err
	}
	status, data, err = c.do(ctx, method, u, body, hdr, tok)
	switch {
	case err != nil:
	case status == http.StatusUnauthorized:
		c.oauth.Reject(tok, source.ClassifyStatus(status, u.Path))
	case status >= 200 && status <= 299:
		c.oauth.Accept(tok)
	}
	return status, data, err
}

// do performs one request with access token tok ("" = none).
func (c *Client) do(ctx context.Context, method string, u *url.URL, body []byte, hdr http.Header, tok string) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), rd)
	if err != nil {
		return 0, nil, errors.New(c.Kind + ": invalid request")
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	for k, vs := range hdr {
		req.Header[http.CanonicalHeaderKey(k)] = append([]string(nil), vs...)
	}
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, c.transportErr(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, c.transportErr(err)
	}
	c.transportOK()
	return resp.StatusCode, data, nil
}

// transportErr turns a transport-level error (whose text contains the full
// request URL incl. host and query) into a short generic phrase that is safe
// to show to viewers. The full redacted error is logged server-side whenever
// the short phrase changes, not on every poll.
func (c *Client) transportErr(err error) error {
	e := source.ClassifyTransport(err)
	e.Msg = c.Kind + ": " + e.Msg
	short := e.Msg
	c.logMu.Lock()
	// A canceled request (viewer gone, config reload) is not a failure.
	if short != c.lastLog && !errors.Is(err, context.Canceled) {
		c.lastLog = short
		slog.Warn("source request failed", "source", c.Name, "err", c.Redact(err).Error())
	}
	c.logMu.Unlock()
	return e
}

// transportOK re-arms transportErr logging after a successful request.
func (c *Client) transportOK() {
	c.logMu.Lock()
	c.lastLog = ""
	c.logMu.Unlock()
}
