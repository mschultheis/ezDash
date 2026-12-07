package schema

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

// Validate checks doc (decoded YAML or JSON) against schema and returns one
// "path: message" string per problem. It supports type, properties, required,
// additionalProperties (bool or schema), items, minItems, maxItems, enum,
// pattern, minimum, maximum, oneOf and $ref to "#/$defs/...".
func Validate(schema map[string]any, doc any) []string {
	v := &validator{root: schema}
	v.check(schema, doc, "")
	return v.errs
}

type validator struct {
	root map[string]any
	errs []string
}

func (v *validator) errf(path, format string, a ...any) {
	if path == "" {
		path = "(root)"
	}
	v.errs = append(v.errs, path+": "+fmt.Sprintf(format, a...))
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func (v *validator) check(s map[string]any, doc any, path string) {
	if ref, ok := s["$ref"].(string); ok {
		name, found := strings.CutPrefix(ref, "#/$defs/")
		defs, _ := v.root["$defs"].(map[string]any)
		target, _ := defs[name].(map[string]any)
		if !found || target == nil {
			v.errf(path, "unresolved $ref %q", ref)
			return
		}
		v.check(target, doc, path)
		return
	}
	if t, ok := s["type"].(string); ok && doc == nil && (t == "object" || t == "array") {
		return // YAML null (empty "sources:" or "tiles:") is treated as absent
	}
	if t, ok := s["type"].(string); ok && !typeOK(t, doc) {
		v.errf(path, "must be %s, got %s", t, kind(doc))
		return
	}
	if en, ok := s["enum"].([]any); ok && !contains(en, doc) {
		v.errf(path, "must be one of %s", listOf(en))
	}
	if alts, ok := s["oneOf"].([]any); ok {
		v.oneOf(alts, doc, path)
	}
	switch d := doc.(type) {
	case string:
		if p, ok := s["pattern"].(string); ok {
			if re, err := regexp.Compile(p); err != nil || !re.MatchString(d) {
				v.errf(path, "%q does not match pattern %s", d, p)
			}
		}
	case map[string]any:
		v.object(s, d, path)
	case []any:
		v.array(s, d, path)
	default:
		if f, ok := toFloat(doc); ok {
			if m, ok := toFloat(s["minimum"]); ok && f < m {
				v.errf(path, "must be >= %v", s["minimum"])
			}
			if m, ok := toFloat(s["maximum"]); ok && f > m {
				v.errf(path, "must be <= %v", s["maximum"])
			}
		}
	}
}

func (v *validator) oneOf(alts []any, doc any, path string) {
	var matched int
	var firstErrs []string
	for i, a := range alts {
		as, _ := a.(map[string]any)
		sub := &validator{root: v.root}
		sub.check(as, doc, path)
		if len(sub.errs) == 0 {
			matched++
		} else if i == 0 || len(alts) == 1 {
			firstErrs = sub.errs
		}
	}
	switch {
	case matched == 1:
	case len(alts) == 1 && matched == 0:
		v.errs = append(v.errs, firstErrs...)
	case matched == 0:
		v.errf(path, "does not match any of the %d allowed schemas", len(alts))
	default:
		v.errf(path, "matches more than one of the allowed schemas")
	}
}

func (v *validator) object(s map[string]any, d map[string]any, path string) {
	props, _ := s["properties"].(map[string]any)
	if req, ok := s["required"].([]any); ok {
		for _, r := range req {
			if k, _ := r.(string); k != "" {
				if _, has := d[k]; !has {
					v.errf(path, "missing required property %q", k)
				}
			}
		}
	}
	for _, k := range sortedKeys(d) {
		if ps, ok := props[k].(map[string]any); ok {
			v.check(ps, d[k], join(path, k))
			continue
		}
		switch ap := s["additionalProperties"].(type) {
		case bool:
			if !ap {
				v.errf(path, "unknown property %q", k)
			}
		case map[string]any:
			v.check(ap, d[k], join(path, k))
		}
	}
}

func (v *validator) array(s map[string]any, d []any, path string) {
	if m, ok := toFloat(s["minItems"]); ok && float64(len(d)) < m {
		v.errf(path, "must have at least %v items", s["minItems"])
	}
	if m, ok := toFloat(s["maxItems"]); ok && float64(len(d)) > m {
		v.errf(path, "must have at most %v items", s["maxItems"])
	}
	if is, ok := s["items"].(map[string]any); ok {
		for i, e := range d {
			v.check(is, e, fmt.Sprintf("%s[%d]", path, i))
		}
	}
}

func typeOK(t string, doc any) bool {
	switch t {
	case "object":
		_, ok := doc.(map[string]any)
		return ok
	case "array":
		_, ok := doc.([]any)
		return ok
	case "string":
		_, ok := doc.(string)
		return ok
	case "boolean":
		_, ok := doc.(bool)
		return ok
	case "number":
		_, ok := toFloat(doc)
		return ok
	case "integer":
		f, ok := toFloat(doc)
		return ok && f == math.Trunc(f)
	case "null":
		return doc == nil
	}
	return true
}

func kind(doc any) string {
	switch doc.(type) {
	case nil:
		return "null"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case bool:
		return "boolean"
	}
	if _, ok := toFloat(doc); ok {
		return "number"
	}
	return fmt.Sprintf("%T", doc)
}

func toFloat(x any) (float64, bool) {
	switch n := x.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func contains(list []any, x any) bool {
	for _, e := range list {
		if reflect.DeepEqual(e, x) {
			return true
		}
	}
	return false
}

func listOf(list []any) string {
	var out []string
	for _, e := range list {
		out = append(out, fmt.Sprint(e))
	}
	return strings.Join(out, ", ")
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
