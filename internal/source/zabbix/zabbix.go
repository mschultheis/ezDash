// Package zabbix implements a data source for the Zabbix JSON-RPC API
// using only the standard library.
package zabbix

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/httpsrc"
)

// Client queries one Zabbix server.
type Client struct {
	h        *httpsrc.Client
	endpoint *url.URL

	mu     sync.Mutex // guards the version probe and nextID
	probed bool
	bearer bool // true: Authorization header (>= 6.4), false: "auth" body field
	nextID int
}

// New builds a Client. A token is mandatory.
func New(cfg config.SourceConfig, r secrets.Resolver) (*Client, error) {
	if cfg.Token == "" {
		return nil, fmt.Errorf("source %q: zabbix requires token", cfg.Name)
	}
	h, err := httpsrc.New("zabbix", cfg, r)
	if err != nil {
		return nil, err
	}
	if h.Token() == "" {
		return nil, fmt.Errorf("source %q: zabbix requires token", cfg.Name)
	}
	ep := *h.Base
	if !strings.HasSuffix(ep.Path, ".php") {
		ep.Path = strings.TrimRight(ep.Path, "/") + "/api_jsonrpc.php"
		ep.RawPath = ""
	}
	return &Client{h: h, endpoint: &ep}, nil
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    string `json:"data"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

// rpc performs one JSON-RPC 2.0 request. withAuth selects whether the token
// is attached (apiinfo.version must be called without it).
func (c *Client) rpc(ctx context.Context, method string, params any, withAuth, bearer bool, out any) error {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.mu.Unlock()

	req := map[string]any{"jsonrpc": "2.0", "method": method, "params": params, "id": id}
	hdr := http.Header{"Content-Type": {"application/json-rpc"}}
	if withAuth {
		if bearer {
			hdr.Set("Authorization", "Bearer "+c.h.Token())
		} else {
			req["auth"] = c.h.Token()
		}
	}
	body, err := json.Marshal(req)
	if err != nil {
		return errors.New("zabbix: invalid request")
	}
	status, data, err := c.h.Do(ctx, http.MethodPost, c.endpoint, body, hdr)
	if err != nil {
		return err
	}
	var resp rpcResponse
	jsonErr := json.NewDecoder(bytes.NewReader(data)).Decode(&resp)
	if jsonErr == nil && resp.Error != nil {
		msg := strings.TrimSpace(resp.Error.Message + " " + resp.Error.Data)
		return c.h.Redact(fmt.Errorf("zabbix: %s", msg))
	}
	if status < 200 || status > 299 {
		return fmt.Errorf("zabbix: HTTP %d", status)
	}
	if jsonErr != nil {
		return errors.New("zabbix: invalid JSON response")
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(resp.Result, out); err != nil {
		return errors.New("zabbix: invalid JSON response")
	}
	return nil
}

// authMode returns whether bearer auth applies, probing apiinfo.version
// (unauthenticated) until it succeeds once; the outcome is then cached.
func (c *Client) authMode(ctx context.Context) (bool, error) {
	c.mu.Lock()
	if c.probed {
		b := c.bearer
		c.mu.Unlock()
		return b, nil
	}
	c.mu.Unlock()
	var ver string
	if err := c.rpc(ctx, "apiinfo.version", []any{}, false, false, &ver); err != nil {
		return false, err
	}
	bearer, ok := bearerSupported(ver)
	if !ok {
		return false, errors.New("zabbix: unrecognized API version")
	}
	c.mu.Lock()
	c.probed, c.bearer = true, bearer
	c.mu.Unlock()
	return bearer, nil
}

// bearerSupported reports whether version ("major.minor[.patch][suffix]")
// is >= 6.4, the first release accepting the Authorization header.
func bearerSupported(version string) (bearer, ok bool) {
	parts := strings.SplitN(strings.TrimSpace(version), ".", 3)
	if len(parts) < 2 {
		return false, false
	}
	num := func(s string) (int, bool) {
		end := 0
		for end < len(s) && s[end] >= '0' && s[end] <= '9' {
			end++
		}
		n, err := strconv.Atoi(s[:end])
		return n, err == nil
	}
	major, ok1 := num(parts[0])
	minor, ok2 := num(parts[1])
	if !ok1 || !ok2 {
		return false, false
	}
	return major > 6 || (major == 6 && minor >= 4), true
}

// call invokes an authenticated API method and decodes its result into out.
func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	bearer, err := c.authMode(ctx)
	if err != nil {
		return err
	}
	return c.rpc(ctx, method, params, true, bearer, out)
}

// item is the subset of a Zabbix item used by the source. Zabbix returns
// every field as a JSON string.
type item struct {
	ItemID    string `json:"itemid"`
	Name      string `json:"name"`
	Key       string `json:"key_"`
	ValueType string `json:"value_type"` // 0 float, 1 char, 2 log, 3 unsigned, 4 text, 5 binary, 6 json
	Units     string `json:"units"`
	LastValue string `json:"lastvalue"`
	LastClock string `json:"lastclock"` // "0": no value yet
}

// numeric reports whether the item holds float or unsigned values.
func (it item) numeric() bool { return it.ValueType == "0" || it.ValueType == "3" }

// labels returns the series labels shared by Instant and Range. The host is
// fixed by the query and therefore not a label.
func (it item) labels() map[string]string {
	return map[string]string{"key": it.Key, "name": it.Name}
}

// items resolves a query to its numeric items, sorted by key. A wildcard
// query skips non-numeric items; an exact key that is not numeric is an error.
func (c *Client) items(ctx context.Context, q Query) ([]item, error) {
	params := map[string]any{
		"output": []string{"itemid", "name", "key_", "value_type", "units", "lastvalue", "lastclock"},
		"host":   q.Host,
	}
	if q.Wildcard {
		params["search"] = map[string]string{"key_": q.Key}
		params["searchWildcardsEnabled"] = true
	} else {
		params["filter"] = map[string]string{"key_": q.Key}
	}
	var items []item
	if err := c.call(ctx, "item.get", params, &items); err != nil {
		return nil, err
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Key < items[j].Key })
	out := items[:0]
	for _, it := range items {
		switch {
		case it.numeric():
			out = append(out, it)
		case !q.Wildcard:
			return nil, c.h.Redact(fmt.Errorf("item %q on %q is not numeric", it.Key, q.Host))
		}
	}
	return out, nil
}

// Instant returns the latest value of every item matching query
// ("<host>:<item key>"), one sample per item.
func (c *Client) Instant(ctx context.Context, query string) ([]source.Sample, error) {
	q, err := ParseQuery(query)
	if err != nil {
		return nil, err
	}
	items, err := c.items(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]source.Sample, 0, len(items))
	for _, it := range items {
		s := source.Sample{Labels: it.labels()}
		if it.LastClock != "0" {
			if v, err := strconv.ParseFloat(it.LastValue, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
				s.Value = &v
			}
		}
		out = append(out, s)
	}
	return out, nil
}
