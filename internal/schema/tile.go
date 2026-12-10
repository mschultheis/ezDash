package schema

// field is one tile property with the widgets it applies to (nil = all).
type field struct {
	name    string
	schema  obj
	widgets []any
}

func w(ws ...string) []any {
	out := make([]any, len(ws))
	for i, s := range ws {
		out[i] = s
	}
	return out
}

func num(label string) obj { return obj{"type": "number", "x-ezdash-label": label} }

// binding is one value (stat, list) or series (timeseries) entry.
func binding() obj {
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"source", "query"},
		"properties": obj{
			"label":    str("Label"),
			"source":   str("Source"),
			"query":    str("Query"),
			"unit":     str("Unit"),
			"decimals": obj{"type": "integer", "x-ezdash-label": "Decimals"},
			"warn":     num("Warning threshold"),
			"crit":     num("Critical threshold"),
			"max":      num("Maximum"),
			"below":    obj{"type": "boolean", "x-ezdash-label": "Warn when below"},
		},
	}
}

// tileFields is the single place that lists the tile properties.
//
// The widgets of a field (x-ezdash-widgets) say where the editor form shows
// it (UI relevance), not what the loader accepts; fields without it show for
// every widget. values allows the list maximum (20); the stat limit of 3 is
// in the per-widget alternatives of Tile.
func tileFields() []field {
	return []field{
		{name: "id", schema: str("ID")},
		{name: "template", schema: obj{"type": "string", "pattern": templateNamePattern, "x-ezdash-label": "Template"}},
		// Param values are strings to the loader; YAML numbers and booleans
		// are decoded as their text.
		{name: "params", schema: obj{
			"type":                 "object",
			"additionalProperties": obj{"type": []any{"string", "number", "boolean"}},
			"x-ezdash-label":       "Template parameters",
		}},
		{name: "title", schema: str("Title")},
		{name: "icon", schema: str("Icon")},
		{name: "icon_color", schema: obj{"type": "string", "enum": []any{"mono", "brand"}, "x-ezdash-label": "Icon colour"}},
		{name: "href", schema: obj{"type": "string", "pattern": hrefPattern, "x-ezdash-label": "Link"}},
		{name: "widget", schema: obj{"type": "string", "enum": w(Widgets...), "x-ezdash-label": "Widget type"}},
		{name: "size", schema: obj{"type": "string", "pattern": sizePattern, "x-ezdash-label": "Size"}},
		{name: "interval", schema: duration("Interval")},
		{name: "range", schema: duration("Range"), widgets: w("stat", "timeseries", "list")},
		{name: "check", schema: checkSchema(true)},
		{name: "values", widgets: w("stat", "list"), schema: obj{
			"type": "array", "maxItems": maxListValues, "items": binding(), "x-ezdash-label": "Values",
		}},
		{name: "sparkline", widgets: w("stat", "list"), schema: obj{"type": "boolean", "x-ezdash-label": "Sparkline"}},
		{name: "mobile", schema: obj{
			"type":                 "object",
			"additionalProperties": false,
			"x-ezdash-label":       "Phone",
			"properties": obj{
				"size": obj{"type": "string", "pattern": mobileSizePattern, "x-ezdash-label": "Size"},
				"hide": obj{"type": "boolean", "x-ezdash-label": "Hide"},
			},
		}},
		{name: "keywords", schema: obj{
			"type": "array", "maxItems": maxKeywords, "items": obj{"type": "string"}, "x-ezdash-label": "Keywords",
		}},
		{name: "series", widgets: w("timeseries"), schema: obj{
			"type": "array", "items": binding(), "x-ezdash-label": "Rows",
		}},
	}
}

const (
	maxStatValues = 3
	maxListValues = 20
	maxKeywords   = 10
)

// templateOnly are the tile fields that only a template tile has;
// fromTemplate are the ones a template tile takes from its template.
var (
	templateOnly = []string{"template", "params"}
	fromTemplate = []string{"widget", "values", "series", "sparkline"}
)

// forbid returns properties that must not be present (boolean schema false).
func forbid(names ...string) obj {
	out := obj{}
	for _, n := range names {
		out[n] = false
	}
	return out
}

// Tile returns the schema of one dashboard tile: either a tile with widget
// (stat with at most 3 values, or another widget) or a template tile, which
// takes widget, values, series and sparkline from its template.
//
// Shape for the editor form: every field, with its x-ezdash-label and
// x-ezdash-widgets, is in the top-level "properties". The "oneOf"
// alternatives only add constraints (required, enum, maxItems, and false
// for fields that are not allowed in that alternative); they carry no
// labels and need not be read to build the form.
func Tile() map[string]any {
	props := obj{}
	for _, f := range tileFields() {
		s := f.schema
		if f.widgets != nil {
			s["x-ezdash-widgets"] = f.widgets
		}
		props[f.name] = s
	}
	stat := forbid(templateOnly...)
	stat["widget"] = obj{"enum": []any{"stat"}}
	stat["values"] = obj{"maxItems": maxStatValues}
	other := forbid(templateOnly...)
	var others []any
	for _, wd := range Widgets {
		if wd != "stat" {
			others = append(others, wd)
		}
	}
	other["widget"] = obj{"enum": others}
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"properties":           props,
		"oneOf": []any{
			obj{"required": []any{"widget"}, "properties": stat},
			obj{"required": []any{"widget"}, "properties": other},
			obj{"required": []any{"template"}, "properties": forbid(fromTemplate...)},
		},
	}
}

// templateTile is the tile of a widget template: no id, template or params,
// and no patterns on strings (they may hold {{param}} placeholders).
func templateTile() obj {
	props := obj{}
	for _, f := range tileFields() {
		// mobile, keywords and icon_color are not template fields (the loader rejects them).
		if f.name == "id" || f.name == "template" || f.name == "params" || f.name == "mobile" || f.name == "keywords" || f.name == "icon_color" {
			continue
		}
		s := f.schema
		delete(s, "pattern")
		if f.name == "check" {
			s = checkSchema(false)
		}
		if f.widgets != nil {
			s["x-ezdash-widgets"] = f.widgets
		}
		props[f.name] = s
	}
	// Template bindings also take when: (dropped if it expands to empty).
	for _, n := range []string{"values", "series"} {
		b := binding()
		b["properties"].(obj)["when"] = str("Only if (placeholder not empty)")
		props[n].(obj)["items"] = b
	}
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"widget"},
		"properties":           props,
	}
}

// checkSchema is a tile check: one of http, tcp, docker (container name) or
// kubernetes (<namespace>/<service>). The loader enforces "exactly one";
// the schema does not, as dashboard.yaml files of older releases may set
// http and tcp together or leave the check empty (loaded with a warning).
// Template checks may hold {{param}} placeholders, so they get no patterns.
func checkSchema(patterns bool) obj {
	docker := str("Docker container")
	kube := str("Kubernetes Service (namespace/name)")
	if patterns {
		docker["pattern"] = `^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`
		kube["pattern"] = `^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?/[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`
	}
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"x-ezdash-label":       "Check",
		"properties": obj{
			"http":       str("HTTP URL"),
			"tcp":        str("TCP (host:port)"),
			"docker":     docker,
			"kubernetes": kube,
		},
	}
}
