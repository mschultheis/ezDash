package httpjson

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// parsePromText converts the Prometheus text exposition format into
// map[metric][]any{map{"labels": map[string]any, "value": float64|nil}} so the
// usual jsonpath queries work on it. Comments, HELP and TYPE lines are
// skipped, timestamps are ignored, NaN and infinite values become nil.
func parsePromText(data []byte) (any, error) {
	out := map[string]any{}
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, labels, value, err := parsePromLine(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		var v any
		if !math.IsNaN(value) && !math.IsInf(value, 0) {
			v = value
		}
		list, _ := out[name].([]any)
		out[name] = append(list, map[string]any{"labels": labels, "value": v})
	}
	return out, nil
}

func isPromNameByte(c byte) bool {
	return c == '_' || c == ':' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// parsePromLine parses `name[{labels}] value [timestamp]`.
func parsePromLine(line string) (name string, labels map[string]any, value float64, err error) {
	i := 0
	for i < len(line) && isPromNameByte(line[i]) {
		i++
	}
	if i == 0 {
		return "", nil, 0, fmt.Errorf("missing metric name")
	}
	name = line[:i]
	labels = map[string]any{}
	rest := line[i:]
	if strings.HasPrefix(rest, "{") {
		rest, err = parsePromLabels(rest[1:], labels)
		if err != nil {
			return "", nil, 0, err
		}
	}
	fields := strings.Fields(rest)
	if len(fields) < 1 || len(fields) > 2 {
		return "", nil, 0, fmt.Errorf("expected a value after the metric")
	}
	value, err = strconv.ParseFloat(fields[0], 64)
	if err != nil {
		// ParseFloat reports range errors with a usable +-Inf; anything else is bad.
		if ne, ok := err.(*strconv.NumError); !ok || ne.Err != strconv.ErrRange {
			return "", nil, 0, fmt.Errorf("invalid value")
		}
	}
	return name, labels, value, nil
}

// parsePromLabels reads `k="v",k2="v2"}` into labels and returns the text
// after the closing brace.
func parsePromLabels(s string, labels map[string]any) (string, error) {
	for {
		s = strings.TrimLeft(s, " \t")
		if strings.HasPrefix(s, "}") {
			return s[1:], nil
		}
		i := 0
		for i < len(s) && isPromNameByte(s[i]) {
			i++
		}
		if i == 0 || !strings.HasPrefix(s[i:], "=\"") {
			return "", fmt.Errorf("invalid label")
		}
		key := s[:i]
		var val strings.Builder
		j := i + 2
		closed := false
		for j < len(s) && !closed {
			switch c := s[j]; c {
			case '"':
				closed = true
			case '\\':
				j++
				if j >= len(s) {
					return "", fmt.Errorf("unterminated label value")
				}
				switch s[j] {
				case 'n':
					val.WriteByte('\n')
				case '\\', '"':
					val.WriteByte(s[j])
				default:
					val.WriteByte('\\')
					val.WriteByte(s[j])
				}
			default:
				val.WriteByte(c)
			}
			j++
		}
		if !closed {
			return "", fmt.Errorf("unterminated label value")
		}
		labels[key] = val.String()
		s = strings.TrimLeft(s[j:], " \t")
		switch {
		case strings.HasPrefix(s, ","):
			s = s[1:]
		case strings.HasPrefix(s, "}"):
		default:
			return "", fmt.Errorf("invalid label list")
		}
	}
}
