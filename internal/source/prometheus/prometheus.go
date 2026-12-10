// Package prometheus implements source.Instant and source.Ranger against the
// Prometheus HTTP API using only the standard library.
package prometheus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/netdesc"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
)

const defaultTimeout = 10 * time.Second

// maxBody caps the response size read from a source.
const maxBody = 32 << 20

// Client queries one Prometheus-compatible server.
type Client struct {
	name    string
	base    *url.URL
	headers map[string]string
	secrets []string // expanded values to redact from errors
	http    *http.Client

	logMu   sync.Mutex
	lastLog string // short text of the last logged transport error
}

// New builds a Client. URL and header values are expanded immediately so that
// bad secret references fail early (errors name only the reference).
func New(cfg config.SourceConfig, r secrets.Resolver) (*Client, error) {
	raw, err := r.Expand(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("source %q: url: %w", cfg.Name, err)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("source %q: invalid url", cfg.Name)
	}
	c := &Client{name: cfg.Name, base: u, headers: map[string]string{}}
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
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	c.http = &http.Client{
		Timeout: timeout,
		// Never follow redirects: custom headers (API keys) would be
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

func (c *Client) redact(err error) error {
	return errors.New(secrets.Redact(err.Error(), c.secrets...))
}

// transportErr turns a transport-level error (whose text contains the full
// request URL incl. host and query) into a short generic phrase that is safe
// to show to viewers. The full redacted error is logged server-side whenever
// the short phrase changes, not on every poll.
func (c *Client) transportErr(err error) error {
	short := "prometheus: " + netdesc.Describe(err)
	c.logMu.Lock()
	// A canceled request (viewer gone, config reload) is not a failure.
	if short != c.lastLog && !errors.Is(err, context.Canceled) {
		c.lastLog = short
		slog.Warn("source request failed", "source", c.name, "err", c.redact(err).Error())
	}
	c.logMu.Unlock()
	return errors.New(short)
}

// transportOK re-arms transportErr logging after a successful request.
func (c *Client) transportOK() {
	c.logMu.Lock()
	c.lastLog = ""
	c.logMu.Unlock()
}

type envelope struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		ResultType string          `json:"resultType"`
		Result     json.RawMessage `json:"result"`
	} `json:"data"`
}

func (c *Client) get(ctx context.Context, endpoint string, params url.Values) (*envelope, error) {
	u := *c.base
	u.Path = strings.TrimRight(u.Path, "/") + endpoint
	u.RawPath = ""
	q := u.Query()
	for k, vs := range params {
		q[k] = vs
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("prometheus: invalid request")
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, c.transportErr(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, c.transportErr(err)
	}
	c.transportOK()
	var env envelope
	jerr := json.Unmarshal(body, &env)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		if jerr == nil && env.Error != "" {
			return nil, c.redact(fmt.Errorf("prometheus: %s", env.Error))
		}
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if jerr != nil {
		return nil, errors.New("prometheus: invalid JSON response")
	}
	if env.Status != "success" {
		msg := env.Error
		if msg == "" {
			msg = "status " + env.Status
		}
		return nil, c.redact(fmt.Errorf("prometheus: %s", msg))
	}
	return &env, nil
}

// parseValue converts a Prometheus sample value; NaN/Inf become nil.
func parseValue(s string) (*float64, error) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid sample value %q", s)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, nil
	}
	return &f, nil
}

// pair decodes a [timestamp, "value"] pair.
func pair(raw []json.RawMessage) (int64, *float64, error) {
	if len(raw) != 2 {
		return 0, nil, errors.New("malformed sample")
	}
	var ts float64
	var s string
	if err := json.Unmarshal(raw[0], &ts); err != nil {
		return 0, nil, errors.New("malformed sample timestamp")
	}
	if err := json.Unmarshal(raw[1], &s); err != nil {
		return 0, nil, errors.New("malformed sample value")
	}
	v, err := parseValue(s)
	return int64(ts), v, err
}

// Instant implements source.Instant.
func (c *Client) Instant(ctx context.Context, query string) ([]source.Sample, error) {
	env, err := c.get(ctx, "/api/v1/query", url.Values{"query": {query}})
	if err != nil {
		return nil, err
	}
	out, err := decodeInstant(env)
	if err != nil {
		return nil, c.redact(err)
	}
	return out, nil
}

func decodeInstant(env *envelope) ([]source.Sample, error) {
	switch env.Data.ResultType {
	case "scalar", "string":
		var raw []json.RawMessage
		if err := json.Unmarshal(env.Data.Result, &raw); err != nil {
			return nil, errors.New("malformed result")
		}
		if env.Data.ResultType == "string" {
			return nil, errors.New("unsupported result type string")
		}
		_, v, err := pair(raw)
		if err != nil {
			return nil, err
		}
		return []source.Sample{{Labels: map[string]string{}, Value: v}}, nil
	case "vector":
		var res []struct {
			Metric map[string]string `json:"metric"`
			Value  []json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal(env.Data.Result, &res); err != nil {
			return nil, errors.New("malformed result")
		}
		out := make([]source.Sample, 0, len(res))
		for _, r := range res {
			_, v, err := pair(r.Value)
			if err != nil {
				return nil, err
			}
			out = append(out, source.Sample{Labels: r.Metric, Value: v})
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported result type %q", env.Data.ResultType)
	}
}

// Range implements source.Ranger.
func (c *Client) Range(ctx context.Context, query string, start, end time.Time, step time.Duration) ([]source.Series, error) {
	params := url.Values{
		"query": {query},
		"start": {strconv.FormatFloat(float64(start.UnixMilli())/1000, 'f', -1, 64)},
		"end":   {strconv.FormatFloat(float64(end.UnixMilli())/1000, 'f', -1, 64)},
		"step":  {strconv.FormatFloat(step.Seconds(), 'f', -1, 64)},
	}
	env, err := c.get(ctx, "/api/v1/query_range", params)
	if err != nil {
		return nil, err
	}
	if env.Data.ResultType != "matrix" {
		return nil, c.redact(fmt.Errorf("unsupported result type %q", env.Data.ResultType))
	}
	var res []struct {
		Metric map[string]string   `json:"metric"`
		Values [][]json.RawMessage `json:"values"`
	}
	if err := json.Unmarshal(env.Data.Result, &res); err != nil {
		return nil, errors.New("prometheus: malformed result")
	}
	out := make([]source.Series, 0, len(res))
	for _, r := range res {
		s := source.Series{Labels: r.Metric, Points: make([]source.Point, 0, len(r.Values))}
		for _, p := range r.Values {
			t, v, err := pair(p)
			if err != nil {
				return nil, c.redact(err)
			}
			s.Points = append(s.Points, source.Point{T: t, V: v})
		}
		out = append(out, s)
	}
	return out, nil
}
