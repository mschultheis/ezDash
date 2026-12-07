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

// binding is one value (stat) or series (timeseries) entry.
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
// every widget. values keeps maxItems 3 because only stat tiles use it.
func tileFields() []field {
	return []field{
		{name: "id", schema: str("ID")},
		{name: "title", schema: str("Titel")},
		{name: "icon", schema: str("Icon")},
		{name: "href", schema: obj{"type": "string", "pattern": hrefPattern, "x-ezdash-label": "Link"}},
		{name: "widget", schema: obj{"type": "string", "enum": w(Widgets...), "x-ezdash-label": "Widget-Typ"}},
		{name: "size", schema: obj{"type": "string", "pattern": sizePattern, "x-ezdash-label": "Größe"}},
		{name: "interval", schema: duration("Intervall")},
		{name: "range", schema: duration("Zeitraum"), widgets: w("stat", "timeseries")},
		{name: "check", schema: obj{
			"type":                 "object",
			"additionalProperties": false,
			"x-ezdash-label":       "Prüfung",
			"properties": obj{
				"http": str("HTTP-URL"),
				"tcp":  str("TCP (Host:Port)"),
			},
		}},
		{name: "values", widgets: w("stat"), schema: obj{
			"type": "array", "maxItems": 3, "items": binding(), "x-ezdash-label": "Werte",
		}},
		{name: "sparkline", widgets: w("stat"), schema: obj{"type": "boolean", "x-ezdash-label": "Sparkline"}},
		{name: "series", widgets: w("timeseries"), schema: obj{
			"type": "array", "items": binding(), "x-ezdash-label": "Reihen",
		}},
	}
}

// Tile returns the schema of one dashboard tile.
func Tile() map[string]any {
	props := obj{}
	for _, f := range tileFields() {
		s := f.schema
		if f.widgets != nil {
			s["x-ezdash-widgets"] = f.widgets
		}
		props[f.name] = s
	}
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"widget"},
		"properties":           props,
	}
}
