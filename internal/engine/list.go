package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
)

// maxListRows caps the rows of a list tile; further rows are dropped.
const maxListRows = 20

// columnLabel names a series of a binding: the binding label alone if the
// binding has a single series, otherwise followed by the label value (exactly
// one label) or the sorted k=v pairs.
func columnLabel(bindingLabel string, labels map[string]string, many bool) string {
	if !many {
		return bindingLabel
	}
	suffix := labelPairs(labels)
	if len(labels) == 1 {
		for _, v := range labels {
			suffix = v
		}
	}
	return strings.TrimSpace(bindingLabel + " " + suffix)
}

// evaluateList builds the rows of a list tile: one row per binding with zero
// or one sample, one row per sample (sorted by label) otherwise. A failing
// binding keeps its previous rows and makes the tile stale. Rows beyond
// maxListRows are dropped and counted in Message. It returns nil like evaluate.
func evaluateList(old *TileState, t config.Tile, results map[queryKey]*queryResult, chk *check.Result, nowMs int64) *TileState {
	s := &TileState{ID: t.ID, Values: []ValueState{}, Check: chk}
	if old != nil {
		s.Updated = old.Updated
	}
	var errs, msgs []string
	var ei errInfo
	failed, polledOK := false, false
	for i, b := range t.Values {
		r, ok := results[queryKey{b.Source, b.Query}]
		if !ok {
			return nil
		}
		if r.err != nil {
			failed = true
			errs = append(errs, r.err.Error())
			ei = firstClass(ei, r.err, b.Source)
			s.Values = append(s.Values, oldRows(old, b, i)...)
			continue
		}
		polledOK = true
		msgs = append(msgs, r.res.Message)
		n := len(r.res.Samples)
		if n <= 1 {
			v := listValue(b, i, b.Label)
			sampleValue(&v, b, r.res, n-1)
			s.Values = append(s.Values, v)
			continue
		}
		rows := make([]ValueState, n)
		for j, sm := range r.res.Samples {
			rows[j] = listValue(b, i, columnLabel(b.Label, sm.Labels, true))
			sampleValue(&rows[j], b, r.res, j)
		}
		sort.SliceStable(rows, func(a, c int) bool { return rows[a].Label < rows[c].Label })
		s.Values = append(s.Values, rows...)
	}
	if hidden := capRows(s); hidden > 0 {
		msgs = append(msgs, fmt.Sprintf("+%d rows hidden", hidden))
	}
	s.Stale = failed
	s.Error = strings.Join(dedup(errs), "; ")
	s.setClass(t, ei)
	s.checkClass(t, chk)
	s.Message = joinMessages(msgs)
	if polledOK {
		s.Updated = nowMs
	}
	s.Status = tileStatus(s)
	return s
}

func listValue(b config.Binding, i int, label string) ValueState {
	return ValueState{Label: label, Unit: b.Unit, Decimals: b.Decimals, Max: b.Max, bind: i}
}

// oldRows returns the previous rows of binding i re-evaluated against b, or
// one empty row if there are none.
func oldRows(old *TileState, b config.Binding, i int) []ValueState {
	var out []ValueState
	if old != nil {
		for _, v := range old.Values {
			if v.bind != i {
				continue
			}
			nv := listValue(b, i, v.Label)
			nv.Value, nv.Text = v.Value, v.Text
			nv.Status = valueStatus(b, nv.Value)
			out = append(out, nv)
		}
	}
	if len(out) == 0 {
		v := listValue(b, i, b.Label)
		v.Status = StatusUnknown
		out = append(out, v)
	}
	return out
}

// capRows drops rows beyond maxListRows and returns how many were dropped.
func capRows(s *TileState) int {
	if len(s.Values) <= maxListRows {
		return 0
	}
	hidden := len(s.Values) - maxListRows
	s.Values = s.Values[:maxListRows]
	return hidden
}

// rebaseList builds the state of list tile t after a config change: old rows
// of bindings that still exist are kept and re-evaluated, bindings without
// rows get one empty row.
func rebaseList(old *TileState, t config.Tile) *TileState {
	s := &TileState{ID: t.ID, Status: StatusUnknown, Values: []ValueState{}}
	if old != nil {
		s.Updated, s.Stale, s.Error, s.Check, s.Message = old.Updated, old.Stale, old.Error, old.Check, old.Message
		s.ErrorClass, s.Hint, s.errSrc = old.ErrorClass, old.Hint, old.errSrc
	}
	for i, b := range t.Values {
		s.Values = append(s.Values, oldRows(old, b, i)...)
	}
	capRows(s)
	s.Status = tileStatus(s)
	return s
}
