package engine

import (
	"github.com/mschultheis/ezdash/internal/check"
	"github.com/mschultheis/ezdash/internal/config"
)

// Tile and value status values.
const (
	StatusOK      = "ok"
	StatusWarn    = "warn"
	StatusError   = "error"
	StatusUnknown = "unknown"
)

// TileState is the live state of one tile. Updated is Unix milliseconds of the
// last successful poll; it stays unchanged while a source fails (Stale=true).
type TileState struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Updated int64  `json:"updated"`
	Stale   bool   `json:"stale"`
	Error   string `json:"error,omitempty"`
	// ErrorClass is the source.Class* of the first failing value; Hint is the
	// tile's hint for that class (empty: the UI shows its default hint).
	ErrorClass string        `json:"error_class,omitempty"`
	Hint       string        `json:"hint,omitempty"`
	Message    string        `json:"message,omitempty"`
	Values     []ValueState  `json:"values"`
	Check      *check.Result `json:"check,omitempty"`

	errSrc errInfo // log context of ErrorClass
}

// ValueState is one displayed value of a tile. A nil Value means no data.
type ValueState struct {
	Label    string   `json:"label"`
	Value    *float64 `json:"value"`
	Unit     string   `json:"unit"`
	Decimals *int     `json:"decimals,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	Status   string   `json:"status"`
	Text     string   `json:"text,omitempty"`
	bind     int      // index of the binding the value came from
}

// errInfo describes the first classified value error of a tile.
type errInfo struct{ class, path, source string }

var rank = map[string]int{StatusUnknown: 0, StatusOK: 1, StatusWarn: 2, StatusError: 3}

// worse returns the more severe of two statuses.
func worse(a, b string) string {
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// valueStatus evaluates the thresholds of b for v. Crit wins over Warn; Below
// inverts the comparison (the value is bad when it falls below a threshold).
func valueStatus(b config.Binding, v *float64) string {
	if v == nil {
		return StatusUnknown
	}
	exceeds := func(t *float64) bool {
		if t == nil {
			return false
		}
		if b.Below {
			return *v < *t
		}
		return *v > *t
	}
	switch {
	case exceeds(b.Crit):
		return StatusError
	case exceeds(b.Warn):
		return StatusWarn
	}
	return StatusOK
}

// tileStatus is the worst of all value statuses and the check; unknown only
// if there is neither data nor a check result.
func tileStatus(s *TileState) string {
	st := StatusUnknown
	for _, v := range s.Values {
		st = worse(st, v.Status)
	}
	if c := s.Check; c != nil {
		switch {
		case c.Status == StatusUnknown: // platform health not polled yet
		case c.Status != "":
			st = worse(st, c.Status)
		case c.Up:
			st = worse(st, StatusOK)
		default:
			st = StatusError
		}
	}
	if s.Error != "" {
		st = StatusError
	}
	return st
}

// equalState compares two states ignoring Updated.
func equalState(a, b TileState) bool {
	if a.ID != b.ID || a.Status != b.Status || a.Stale != b.Stale || a.Error != b.Error || a.ErrorClass != b.ErrorClass || a.Hint != b.Hint || a.Message != b.Message {
		return false
	}
	if (a.Check == nil) != (b.Check == nil) || (a.Check != nil && *a.Check != *b.Check) {
		return false
	}
	if len(a.Values) != len(b.Values) {
		return false
	}
	for i := range a.Values {
		x, y := a.Values[i], b.Values[i]
		if x.Label != y.Label || x.Unit != y.Unit || x.Status != y.Status || x.Text != y.Text ||
			!eqF(x.Value, y.Value) || !eqF(x.Max, y.Max) || !eqI(x.Decimals, y.Decimals) {
			return false
		}
	}
	return true
}

func eqF(a, b *float64) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
func eqI(a, b *int) bool     { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

// clone returns a deep copy of s; Values is never nil so it always encodes
// as a JSON array.
func (s TileState) clone() TileState {
	vals := make([]ValueState, 0, len(s.Values))
	for _, v := range s.Values {
		v.Value, v.Max, v.Decimals = cpF(v.Value), cpF(v.Max), cpI(v.Decimals)
		vals = append(vals, v)
	}
	s.Values = vals
	if s.Check != nil {
		c := *s.Check
		s.Check = &c
	}
	return s
}

func cpF(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cpI(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
