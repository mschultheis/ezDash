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
	ID      string        `json:"id"`
	Status  string        `json:"status"`
	Updated int64         `json:"updated"`
	Stale   bool          `json:"stale"`
	Error   string        `json:"error,omitempty"`
	Values  []ValueState  `json:"values"`
	Check   *check.Result `json:"check,omitempty"`
}

// ValueState is one displayed value of a tile. A nil Value means no data.
type ValueState struct {
	Label    string   `json:"label"`
	Value    *float64 `json:"value"`
	Unit     string   `json:"unit"`
	Decimals *int     `json:"decimals,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	Status   string   `json:"status"`
}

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
	if s.Check != nil {
		if s.Check.Up {
			st = worse(st, StatusOK)
		} else {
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
	if a.ID != b.ID || a.Status != b.Status || a.Stale != b.Stale || a.Error != b.Error {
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
		if x.Label != y.Label || x.Unit != y.Unit || x.Status != y.Status ||
			!eqF(x.Value, y.Value) || !eqF(x.Max, y.Max) || !eqI(x.Decimals, y.Decimals) {
			return false
		}
	}
	return true
}

func eqF(a, b *float64) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
func eqI(a, b *int) bool     { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

// clone returns a copy whose slices are not shared with s.
func (s TileState) clone() TileState {
	s.Values = append([]ValueState(nil), s.Values...)
	return s
}
