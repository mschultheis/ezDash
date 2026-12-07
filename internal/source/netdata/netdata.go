// Package netdata implements a data source for the Netdata v1 data API
// using only the standard library.
package netdata

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/httpsrc"
)

// Client queries one Netdata agent.
type Client struct {
	h    *httpsrc.Client
	base *url.URL
}

// New builds a Client. The token is optional (Bearer).
func New(cfg config.SourceConfig, r secrets.Resolver) (*Client, error) {
	h, err := httpsrc.New("netdata", cfg, r)
	if err != nil {
		return nil, err
	}
	return &Client{h: h, base: h.Base}, nil
}

type dataResp struct {
	Labels []string     `json:"labels"`
	Data   [][]*float64 `json:"data"` // newest row first; column 0 is time
}

// fetch runs one /api/v1/data request.
func (c *Client) fetch(ctx context.Context, q Query, after, before string, points int64) (*dataResp, error) {
	u := *c.base
	u.Path = strings.TrimRight(u.Path, "/") + "/api/v1/data"
	u.RawPath = ""
	v := url.Values{}
	v.Set("chart", q.Chart)
	if len(q.Dims) > 0 {
		v.Set("dimensions", strings.Join(q.Dims, "|"))
	}
	v.Set("after", after)
	if before != "" {
		v.Set("before", before)
	}
	v.Set("points", strconv.FormatInt(points, 10))
	v.Set("group", "average")
	v.Set("format", "json")
	opts := "seconds"
	if q.Abs {
		opts += ",abs"
	}
	if q.Pct {
		opts += ",percentage"
	}
	v.Set("options", opts)
	u.RawQuery = v.Encode()

	hdr := http.Header{}
	if tok := c.h.Token(); tok != "" {
		hdr.Set("Authorization", "Bearer "+tok)
	}
	status, body, err := c.h.Do(ctx, http.MethodGet, &u, nil, hdr)
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		msg := strings.TrimSpace(string(body))
		if msg == "" {
			msg = "HTTP " + strconv.Itoa(status)
		}
		// Redact before truncating so a secret cut at the boundary cannot leak.
		msg = c.h.Redact(errors.New(msg)).Error()
		if r := []rune(msg); len(r) > 200 {
			msg = string(r[:200])
		}
		return nil, errors.New("netdata: " + msg)
	}
	var d dataResp
	if err := json.Unmarshal(body, &d); err != nil {
		return nil, errors.New("netdata: invalid JSON response")
	}
	return &d, nil
}

// cell returns column i of row, or nil if absent/NaN/Inf.
func cell(row []*float64, i int) *float64 {
	if i >= len(row) || row[i] == nil || math.IsNaN(*row[i]) || math.IsInf(*row[i], 0) {
		return nil
	}
	return row[i]
}

// sumRow adds the non-null value columns; all null yields nil.
func sumRow(row []*float64, ncols int) *float64 {
	var s float64
	found := false
	for i := 1; i < ncols; i++ {
		if v := cell(row, i); v != nil {
			s += *v
			found = true
		}
	}
	if !found {
		return nil
	}
	return &s
}

// Instant returns the newest value per dimension (or their sum).
func (c *Client) Instant(ctx context.Context, query string) ([]source.Sample, error) {
	q, err := ParseQuery(query)
	if err != nil {
		return nil, err
	}
	d, err := c.fetch(ctx, q, "-10", "", 1)
	if err != nil {
		return nil, err
	}
	if len(d.Data) == 0 {
		return nil, nil
	}
	row := d.Data[0]
	if q.Sum {
		return []source.Sample{{Labels: map[string]string{"chart": q.Chart}, Value: sumRow(row, len(d.Labels))}}, nil
	}
	var out []source.Sample
	for i := 1; i < len(d.Labels); i++ {
		out = append(out, source.Sample{
			Labels: map[string]string{"chart": q.Chart, "dimension": d.Labels[i]},
			Value:  cell(row, i),
		})
	}
	return out, nil
}

// Range returns one series per dimension (one for Sum), timestamps ascending
// and snapped to the step grid so the engine can merge across sources.
func (c *Client) Range(ctx context.Context, query string, start, end time.Time, step time.Duration) ([]source.Series, error) {
	q, err := ParseQuery(query)
	if err != nil {
		return nil, err
	}
	stepSec := int64(step / time.Second)
	if stepSec < 1 {
		stepSec = 1
	}
	points := (end.Unix() - start.Unix()) / stepSec
	if points < 1 {
		points = 1
	}
	d, err := c.fetch(ctx, q, strconv.FormatInt(start.Unix(), 10), strconv.FormatInt(end.Unix(), 10), points)
	if err != nil {
		return nil, err
	}
	rows := make([][]*float64, 0, len(d.Data))
	for _, r := range d.Data {
		if len(r) > 0 && r[0] != nil {
			rows = append(rows, r)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return *rows[i][0] < *rows[j][0] })

	snap := func(t float64) int64 { return int64(math.Round(t/float64(stepSec))) * stepSec }
	build := func(labels map[string]string, val func(row []*float64) *float64) source.Series {
		s := source.Series{Labels: labels}
		for _, r := range rows {
			t := snap(*r[0])
			p := source.Point{T: t, V: val(r)}
			if n := len(s.Points); n > 0 && s.Points[n-1].T == t {
				s.Points[n-1] = p // two rows on one grid slot: keep the later
				continue
			}
			s.Points = append(s.Points, p)
		}
		return s
	}
	if q.Sum {
		return []source.Series{build(map[string]string{"chart": q.Chart}, func(r []*float64) *float64 { return sumRow(r, len(d.Labels)) })}, nil
	}
	var out []source.Series
	for i := 1; i < len(d.Labels); i++ {
		i := i
		out = append(out, build(map[string]string{"chart": q.Chart, "dimension": d.Labels[i]}, func(r []*float64) *float64 { return cell(r, i) }))
	}
	return out, nil
}
