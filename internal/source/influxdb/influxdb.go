// Package influxdb implements a data source for InfluxDB using InfluxQL over
// the v1-compatible /query endpoint (served by InfluxDB 1.x, 2.x with a DBRP
// mapping, and 3.x), with the standard library only.
package influxdb

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/httpsrc"
)

// Client queries one InfluxDB server.
type Client struct {
	h        *httpsrc.Client
	endpoint *url.URL
	database string
}

// New builds a Client. A token (Authorization: Token) or basic_auth is
// optional, not both.
func New(cfg config.SourceConfig, r secrets.Resolver) (*Client, error) {
	if cfg.Token != "" && cfg.BasicAuth != nil {
		return nil, errors.New("source " + strconv.Quote(cfg.Name) + ": influxdb: token and basic_auth cannot be combined")
	}
	h, err := httpsrc.New("influxdb", cfg, r)
	if err != nil {
		return nil, err
	}
	ep := *h.Base
	ep.Path = strings.TrimRight(ep.Path, "/") + "/query"
	ep.RawPath = ""
	return &Client{h: h, endpoint: &ep, database: cfg.Database}, nil
}

type response struct {
	Error   string `json:"error"`
	Results []struct {
		Error  string `json:"error"`
		Series []struct {
			Tags    map[string]string `json:"tags"`
			Columns []string          `json:"columns"`
			Values  [][]any           `json:"values"`
		} `json:"series"`
	} `json:"results"`
}

// run sends one query and returns the decoded answer.
func (c *Client) run(ctx context.Context, q string) (*response, error) {
	u := *c.endpoint
	v := url.Values{}
	if c.database != "" {
		v.Set("db", c.database)
	}
	v.Set("epoch", "s")
	v.Set("q", q)
	u.RawQuery = v.Encode()

	hdr := http.Header{}
	if tok := c.h.Token(); tok != "" {
		hdr.Set("Authorization", "Token "+tok)
	}
	status, body, err := c.h.Do(ctx, http.MethodGet, &u, nil, hdr)
	if err != nil {
		return nil, err
	}
	// 401 and 403 first: their JSON "error" text ("authorization failed")
	// would hide the auth hint.
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return nil, source.ClassifyStatus(status, u.Path)
	}
	var resp response
	jsonErr := json.Unmarshal(body, &resp)
	// InfluxDB reports query errors as JSON, usually with HTTP 400.
	if jsonErr == nil {
		if resp.Error != "" {
			return nil, c.serverErr(resp.Error)
		}
		for _, r := range resp.Results {
			if r.Error != "" {
				return nil, c.serverErr(r.Error)
			}
		}
	}
	if status < 200 || status > 299 {
		return nil, source.ClassifyStatus(status, u.Path)
	}
	if jsonErr != nil {
		return nil, source.FormatError(body)
	}
	return &resp, nil
}

// serverErr builds the error for an InfluxDB "error" field. The text is
// redacted before it is cut so a secret cannot survive at the boundary.
func (c *Client) serverErr(msg string) error {
	msg = c.h.Redact(errors.New(strings.TrimSpace(msg))).Error()
	if r := []rune(msg); len(r) > 120 {
		msg = string(r[:120])
	}
	return &source.Error{Class: source.ClassServer, Msg: "influxdb: " + msg}
}

func queryErr(err error) error {
	return &source.Error{Class: source.ClassFormat, Msg: "influxdb: " + err.Error()}
}

func noSeries() error {
	return &source.Error{Class: source.ClassNoValue, Msg: "influxdb: query returned no series"}
}

// number returns v as a finite float, or nil for null and non-numbers.
func number(v any) *float64 {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return &f
}

func cellAt(row []any, i int) any {
	if i < len(row) {
		return row[i]
	}
	return nil
}

// forEachColumn calls fn for every value column (all but "time") of every
// series. The labels are the series tags; several value columns add a
// "field" label.
func forEachColumn(resp *response, fn func(labels map[string]string, col int, rows [][]any)) {
	for _, res := range resp.Results {
		for _, s := range res.Series {
			var cols []int
			for i, name := range s.Columns {
				if name != "time" {
					cols = append(cols, i)
				}
			}
			for _, col := range cols {
				labels := make(map[string]string, len(s.Tags)+1)
				for k, v := range s.Tags {
					labels[k] = v
				}
				if len(cols) > 1 {
					labels["field"] = s.Columns[col]
				}
				fn(labels, col, s.Values)
			}
		}
	}
}

// Instant returns the last non-null value of each series.
func (c *Client) Instant(ctx context.Context, query string) ([]source.Sample, error) {
	if err := config.CheckInfluxQuery(query); err != nil {
		return nil, queryErr(err)
	}
	q := strings.NewReplacer("$timeFilter", "time > now() - 10m", "$interval", "1m").Replace(query)
	resp, err := c.run(ctx, q)
	if err != nil {
		return nil, err
	}
	var out []source.Sample
	forEachColumn(resp, func(labels map[string]string, col int, rows [][]any) {
		var val *float64
		for i := len(rows) - 1; i >= 0 && val == nil; i-- {
			val = number(cellAt(rows[i], col))
		}
		out = append(out, source.Sample{Labels: labels, Value: val})
	})
	if len(out) == 0 {
		return nil, noSeries()
	}
	return out, nil
}

// Range returns one series per tag set (and value column).
func (c *Client) Range(ctx context.Context, query string, start, end time.Time, step time.Duration) ([]source.Series, error) {
	if err := config.CheckInfluxQuery(query); err != nil {
		return nil, queryErr(err)
	}
	stepSec := max(int64(step/time.Second), 1)
	q := strings.NewReplacer(
		"$timeFilter", "time >= "+strconv.FormatInt(start.Unix(), 10)+"s AND time <= "+strconv.FormatInt(end.Unix(), 10)+"s",
		"$interval", strconv.FormatInt(stepSec, 10)+"s",
	).Replace(query)
	resp, err := c.run(ctx, q)
	if err != nil {
		return nil, err
	}
	var out []source.Series
	forEachColumn(resp, func(labels map[string]string, col int, rows [][]any) {
		s := source.Series{Labels: labels}
		for _, row := range rows {
			if t, ok := cellAt(row, 0).(float64); ok {
				s.Points = append(s.Points, source.Point{T: int64(t), V: number(cellAt(row, col))})
			}
		}
		out = append(out, s)
	})
	if len(out) == 0 {
		return nil, noSeries()
	}
	return out, nil
}
