package zabbix

import (
	"context"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/mschultheis/ezdash/internal/source"
)

// historyMax is the longest range served from raw history; longer ranges
// use the hourly trends.
const historyMax = 48 * time.Hour

// rawPoint is one history or trend row; Zabbix returns all fields as strings.
type rawPoint struct {
	ItemID string `json:"itemid"`
	Clock  string `json:"clock"`
	Value  string `json:"value"`
}

// trendRow is one trend.get row (hourly aggregate).
type trendRow struct {
	ItemID   string `json:"itemid"`
	Clock    string `json:"clock"`
	ValueAvg string `json:"value_avg"`
}

// bucket averages points into step-aligned buckets keyed floor(clock/step)*step,
// ascending. Unparsable or non-finite values are skipped; empty buckets are
// not produced. Aligning to the grid keeps series mergeable on one timeline.
// When the item is polled less often than step (e.g. every 3m at a 90s step),
// every other bucket would stay empty and the chart could draw no line; the
// bucket then widens to a multiple of step that holds at least one sample
// (see effectiveStep).
func bucket(points []rawPoint, step time.Duration) []source.Point {
	stepSec := effectiveStep(points, int64(step/time.Second))
	type acc struct {
		sum float64
		n   int
	}
	sums := map[int64]*acc{}
	for _, p := range points {
		clock, err := strconv.ParseInt(p.Clock, 10, 64)
		if err != nil || clock < 0 {
			continue
		}
		v, err := strconv.ParseFloat(p.Value, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		k := clock / stepSec * stepSec
		a := sums[k]
		if a == nil {
			a = &acc{}
			sums[k] = a
		}
		a.sum += v
		a.n++
	}
	out := make([]source.Point, 0, len(sums))
	for k, a := range sums {
		v := a.sum / float64(a.n)
		out = append(out, source.Point{T: k, V: &v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].T < out[j].T })
	return out
}

// Range returns one step-aligned series per item matching query
// ("<host>:<item key>"): raw history up to 48 h, hourly trends beyond.
func (c *Client) Range(ctx context.Context, query string, start, end time.Time, step time.Duration) ([]source.Series, error) {
	q, err := ParseQuery(query)
	if err != nil {
		return nil, err
	}
	items, err := c.items(ctx, q)
	if err != nil {
		return nil, err
	}
	byItem := map[string][]rawPoint{}
	if len(items) > 0 {
		if end.Sub(start) <= historyMax {
			err = c.history(ctx, items, start, end, byItem)
		} else {
			err = c.trends(ctx, items, start, end, byItem)
		}
		if err != nil {
			return nil, err
		}
	}
	out := make([]source.Series, 0, len(items))
	for _, it := range items {
		out = append(out, source.Series{Labels: it.labels(), Points: bucket(byItem[it.ItemID], step)})
	}
	return out, nil
}

// history fetches raw values, one history.get call per distinct value_type.
func (c *Client) history(ctx context.Context, items []item, start, end time.Time, into map[string][]rawPoint) error {
	ids := map[string][]string{}
	var types []string
	for _, it := range items {
		if _, ok := ids[it.ValueType]; !ok {
			types = append(types, it.ValueType)
		}
		ids[it.ValueType] = append(ids[it.ValueType], it.ItemID)
	}
	sort.Strings(types)
	for _, vt := range types {
		h, _ := strconv.Atoi(vt)
		params := map[string]any{
			"history":   h,
			"itemids":   ids[vt],
			"time_from": start.Unix(),
			"time_till": end.Unix(),
			"sortfield": "clock",
			"sortorder": "ASC",
			"output":    "extend",
		}
		var rows []rawPoint
		if err := c.call(ctx, "history.get", params, &rows); err != nil {
			return err
		}
		for _, r := range rows {
			into[r.ItemID] = append(into[r.ItemID], r)
		}
	}
	return nil
}

// trends fetches hourly averages for all items in one trend.get call.
func (c *Client) trends(ctx context.Context, items []item, start, end time.Time, into map[string][]rawPoint) error {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ItemID)
	}
	params := map[string]any{
		"output":    []string{"itemid", "clock", "value_avg"},
		"itemids":   ids,
		"time_from": start.Unix(),
		"time_till": end.Unix(),
	}
	var rows []trendRow
	if err := c.call(ctx, "trend.get", params, &rows); err != nil {
		return err
	}
	for _, r := range rows {
		into[r.ItemID] = append(into[r.ItemID], rawPoint{ItemID: r.ItemID, Clock: r.Clock, Value: r.ValueAvg})
	}
	return nil
}

// effectiveStep returns stepSec (at least 1), or, when the median interval
// between samples exceeds 1.5 steps, the smallest multiple of stepSec that is
// at least 1.2 times that interval, so polling jitter leaves no bucket empty.
func effectiveStep(points []rawPoint, stepSec int64) int64 {
	if stepSec < 1 {
		stepSec = 1
	}
	clocks := make([]int64, 0, len(points))
	for _, p := range points {
		if c, err := strconv.ParseInt(p.Clock, 10, 64); err == nil && c >= 0 {
			clocks = append(clocks, c)
		}
	}
	if len(clocks) < 3 {
		return stepSec
	}
	sort.Slice(clocks, func(i, j int) bool { return clocks[i] < clocks[j] })
	gaps := make([]int64, 0, len(clocks)-1)
	for i := 1; i < len(clocks); i++ {
		gaps = append(gaps, clocks[i]-clocks[i-1])
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i] < gaps[j] })
	med := gaps[len(gaps)/2]
	if 2*med <= 3*stepSec {
		return stepSec
	}
	n := (12*med + 10*stepSec - 1) / (10 * stepSec) // ceil(1.2*med/step)
	return n * stepSec
}
