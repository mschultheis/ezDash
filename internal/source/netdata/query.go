package netdata

import (
	"fmt"
	"strings"
)

// Query is a parsed netdata query: sum(abs(pct(chart{dim,...}))).
type Query struct {
	Chart         string
	Dims          []string
	Sum, Abs, Pct bool
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("netdata: invalid query: "+format, a...)
}

func isChartChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		c == '_' || c == '.' || c == '-'
}

// ParseQuery parses expr := fn "(" expr ")" | chart [ "{" dim ("," dim)* "}" ]
// with fn in {sum, abs, pct}, each at most once.
func ParseQuery(s string) (Query, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Query{}, invalid("empty")
	}
	var q Query
	for {
		i := 0
		for i < len(s) && isChartChar(s[i]) {
			i++
		}
		ident := s[:i]
		if ident == "" {
			return Query{}, invalid("expected chart or function at %q", s)
		}
		rest := s[i:]
		if strings.HasPrefix(rest, "(") {
			var flag *bool
			switch ident {
			case "sum":
				flag = &q.Sum
			case "abs":
				flag = &q.Abs
			case "pct":
				flag = &q.Pct
			default:
				return Query{}, invalid("unknown function %q", ident)
			}
			if *flag {
				return Query{}, invalid("function %q used twice", ident)
			}
			*flag = true
			if !strings.HasSuffix(rest, ")") {
				return Query{}, invalid("missing closing parenthesis")
			}
			s = strings.TrimSpace(rest[1 : len(rest)-1])
			if s == "" {
				return Query{}, invalid("empty argument to %s()", ident)
			}
			continue
		}
		q.Chart = ident
		switch {
		case rest == "":
		case rest[0] == '{':
			if !strings.HasSuffix(rest, "}") {
				return Query{}, invalid("missing closing brace")
			}
			for _, d := range strings.Split(rest[1:len(rest)-1], ",") {
				d = strings.TrimSpace(d)
				if d == "" {
					return Query{}, invalid("empty dimension")
				}
				if strings.ContainsAny(d, "{}()|") {
					return Query{}, invalid("bad dimension %q", d)
				}
				q.Dims = append(q.Dims, d)
			}
		default:
			return Query{}, invalid("unexpected %q after chart", rest)
		}
		return q, nil
	}
}
