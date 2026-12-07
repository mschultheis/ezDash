package script

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mschultheis/ezdash/internal/source"
)

// Limits of output format version 1.
const (
	maxPoints  = 1000 // per series
	maxEntries = 200  // values and texts together
	maxText    = 200  // characters per text
)

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// Output is a parsed script output document (format version 1).
type Output struct {
	Version int
	Status  string // "", "ok", "warn" or "error"
	Message string
	Values  map[string]float64
	Texts   map[string]string
	// Series holds history points per name; every V is non-nil.
	Series map[string][]source.Point
}

type rawOutput struct {
	Version json.RawMessage            `json:"version"`
	Status  string                     `json:"status"`
	Message string                     `json:"message"`
	Values  map[string]json.RawMessage `json:"values"`
	Texts   map[string]json.RawMessage `json:"texts"`
	Series  map[string]json.RawMessage `json:"series"`
}

// ParseOutput parses and validates a script's stdout. Errors never contain
// text values, only names.
func ParseOutput(b []byte) (Output, error) {
	if !json.Valid(b) || len(bytes.TrimSpace(b)) == 0 || bytes.TrimSpace(b)[0] != '{' {
		return Output{}, errors.New("not valid JSON")
	}
	// The version is checked first so that a newer document is reported as
	// such rather than by its first unknown field.
	var probe struct {
		Version json.RawMessage `json:"version"`
	}
	if err := json.Unmarshal(b, &probe); err != nil {
		return Output{}, errors.New("not valid JSON")
	}
	if probe.Version == nil || string(probe.Version) == "null" {
		return Output{}, errors.New("version is required")
	}
	version, err := strconv.Atoi(string(probe.Version))
	if err != nil {
		return Output{}, errors.New("version must be an integer")
	}
	if version != 1 {
		return Output{}, fmt.Errorf("unsupported output version %d (supported: 1)", version)
	}

	var raw rawOutput
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Output{}, errors.New(strings.TrimPrefix(err.Error(), "json: "))
	}
	out := Output{Version: version, Status: raw.Status, Message: raw.Message}
	switch raw.Status {
	case "", "ok", "warn", "error":
	default:
		return Output{}, fmt.Errorf("invalid status %q", raw.Status)
	}
	if len(raw.Values)+len(raw.Texts) > maxEntries {
		return Output{}, fmt.Errorf("more than %d values and texts", maxEntries)
	}
	for _, name := range sortedKeys(raw.Values) {
		if !namePattern.MatchString(name) {
			return Output{}, fmt.Errorf("invalid name %q", name)
		}
		v, ok := parseNumber(raw.Values[name])
		if !ok {
			return Output{}, fmt.Errorf("value %q: not a number", name)
		}
		if out.Values == nil {
			out.Values = map[string]float64{}
		}
		out.Values[name] = v
	}
	for _, name := range sortedKeys(raw.Texts) {
		if !namePattern.MatchString(name) {
			return Output{}, fmt.Errorf("invalid name %q", name)
		}
		if _, dup := raw.Values[name]; dup {
			return Output{}, fmt.Errorf("duplicate name %q in values and texts", name)
		}
		var s string
		if err := json.Unmarshal(raw.Texts[name], &s); err != nil || string(raw.Texts[name]) == "null" {
			return Output{}, fmt.Errorf("text %q: not a string", name)
		}
		if utf8.RuneCountInString(s) > maxText {
			return Output{}, fmt.Errorf("text %q: longer than %d characters", name, maxText)
		}
		if out.Texts == nil {
			out.Texts = map[string]string{}
		}
		out.Texts[name] = s
	}
	for _, name := range sortedKeys(raw.Series) {
		if !namePattern.MatchString(name) {
			return Output{}, fmt.Errorf("invalid name %q", name)
		}
		pts, err := parseSeries(raw.Series[name])
		if err != nil {
			return Output{}, fmt.Errorf("series %q: %w", name, err)
		}
		if out.Series == nil {
			out.Series = map[string][]source.Point{}
		}
		out.Series[name] = pts
	}
	return out, nil
}

func parseSeries(b json.RawMessage) ([]source.Point, error) {
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil || string(b) == "null" {
		return nil, errors.New("not an array of points")
	}
	if len(raw) > maxPoints {
		return nil, fmt.Errorf("more than %d points", maxPoints)
	}
	pts := make([]source.Point, 0, len(raw))
	for i, rp := range raw {
		var pair []json.RawMessage
		if err := json.Unmarshal(rp, &pair); err != nil || len(pair) != 2 {
			return nil, fmt.Errorf("point %d: want [unix seconds, number]", i)
		}
		t, err := strconv.ParseInt(string(pair[0]), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("point %d: time is not an integer", i)
		}
		v, ok := parseNumber(pair[1])
		if !ok {
			return nil, fmt.Errorf("point %d: value is not a number", i)
		}
		pts = append(pts, source.Point{T: t, V: &v})
	}
	return pts, nil
}

// parseNumber accepts a finite JSON number literal only.
func parseNumber(b json.RawMessage) (float64, bool) {
	s := string(b)
	if s == "" || (s[0] != '-' && (s[0] < '0' || s[0] > '9')) {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return v, true
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
