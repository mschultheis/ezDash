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
			"label":    str("Beschriftung"),
			"source":   str("Quelle"),
			"query":    str("Abfrage"),
			"unit":     str("Einheit"),
			"decimals": obj{"type": "integer", "x-ezdash-label": "Nachkommastellen"},
			"warn":     num("Warnschwelle"),
			"crit":     num("Kritische Schwelle"),
			"max":      num("Maximum"),
			"below":    obj{"type": "boolean", "x-ezdash-label": "Unterschreiten warnt"},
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
		{name: "template", schema: obj{"type": "string", "pattern": templateNamePattern, "x-ezdash-label": "Vorlage"}},
		// Param values are strings to the loader; YAML numbers and booleans
		// are decoded as their text.
		{name: "params", schema: obj{
			"type":                 "object",
			"additionalProperties": obj{"type": []any{"string", "number", "boolean"}},
			"x-ezdash-label":       "Vorlagen-Parameter",
		}},
		{name: "title", schema: str("Titel")},
		{name: "icon", schema: str("Icon")},
		{name: "href", schema: obj{"type": "string", "pattern": hrefPattern, "x-ezdash-label": "Link"}},
		{name: "widget", schema: obj{"type": "string", "enum": w(Widgets...), "x-ezdash-label": "Widget-Typ"}},
		{name: "size", schema: obj{"type": "string", "pattern": sizePattern, "x-ezdash-label": "Größe"}},
		{name: "interval", schema: duration("Intervall")},
		{name: "range", schema: duration("Zeitraum"), widgets: w("stat", "timeseries", "list")},
		{name: "check", schema: obj{
			"type":                 "object",
			"additionalProperties": false,
			"x-ezdash-label":       "Prüfung",
			"properties": obj{
				"http": str("HTTP-URL"),
				"tcp":  str("TCP (Host:Port)"),
			},
		}},
		{name: "values", widgets: w("stat", "list"), schema: obj{
			"type": "array", "maxItems": maxListValues, "items": binding(), "x-ezdash-label": "Werte",
		}},
		{name: "sparkline", widgets: w("stat", "list"), schema: obj{"type": "boolean", "x-ezdash-label": "Sparkline"}},
		{name: "mobile", schema: obj{
			"type":                 "object",
			"additionalProperties": false,
			"x-ezdash-label":       "Smartphone",
			"properties": obj{
				"size": obj{"type": "string", "pattern": mobileSizePattern, "x-ezdash-label": "Größe"},
				"hide": obj{"type": "boolean", "x-ezdash-label": "Ausblenden"},
			},
		}},
		{name: "keywords", schema: obj{
			"type": "array", "maxItems": maxKeywords, "items": obj{"type": "string"}, "x-ezdash-label": "Suchbegriffe",
		}},
		{name: "series", widgets: w("timeseries"), schema: obj{
			"type": "array", "items": binding(), "x-ezdash-label": "Reihen",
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
		// mobile and keywords are not template fields (the loader rejects them).
		if f.name == "id" || f.name == "template" || f.name == "params" || f.name == "mobile" || f.name == "keywords" {
			continue
		}
		s := f.schema
		delete(s, "pattern")
		if f.widgets != nil {
			s["x-ezdash-widgets"] = f.widgets
		}
		props[f.name] = s
	}
	// Template bindings also take when: (dropped if it expands to empty).
	for _, n := range []string{"values", "series"} {
		b := binding()
		b["properties"].(obj)["when"] = str("Nur wenn (Platzhalter nicht leer)")
		props[n].(obj)["items"] = b
	}
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"widget"},
		"properties":           props,
	}
}
