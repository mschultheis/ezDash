// Package schema holds the JSON Schema (draft 2020-12) of the three config
// files and a small validator for the subset of keywords they use.
//
// Extensions understood by the editor:
//
//	x-ezdash-secret: true          the field takes only secret references
//	x-ezdash-secret-keys: regexp   map keys matching it take only references
//	x-ezdash-widgets: [..]         the editor form shows the field for these
//	                               widgets only (UI relevance, not what the
//	                               loader accepts)
//	x-ezdash-label: "..."          German form label
package schema

import (
	"bytes"
	"encoding/json"
	"sort"
)

const (
	draft = "https://json-schema.org/draft/2020-12/schema"
	idFmt = "https://ezdash.dev/schema/"

	durationPattern = `^([0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h))+$`
	sizePattern     = `^(s|m|l|xl|[1-8]x[1-6])$`
	hrefPattern     = `^[hH][tT][tT][pP][sS]?://[^\s/?#]+\S*$`

	// SecretKeys matches header names whose values may only be secret references.
	SecretKeys = `(?i)authorization|token|key|secret|pass|cookie|auth`
)

type obj = map[string]any

// Widgets lists the tile widgets in the order the editor offers them.
var Widgets = []string{"stat", "timeseries", "status", "link"}

// sourceTypes is the table of source types: adding a type is one entry that
// returns the schema of its sources.yaml entry.
var sourceTypes = map[string]func() obj{
	"prometheus": prometheusSource,
}

// File returns the schema of "ezdash", "sources" or "dashboard".
func File(name string) (map[string]any, bool) {
	var s obj
	switch name {
	case "ezdash":
		s = ezdashFile()
	case "sources":
		s = sourcesFile()
	case "dashboard":
		s = dashboardFile()
	default:
		return nil, false
	}
	s["$schema"] = draft
	s["$id"] = idFmt + name + ".schema.json"
	return s, true
}

// Names lists the schema file names.
func Names() []string { return []string{"dashboard", "ezdash", "sources"} }

// Marshal renders a schema as the canonical file content: 2-space indent,
// sorted keys, trailing newline.
func Marshal(s map[string]any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(s); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// FileJSON is Marshal(File(name)).
func FileJSON(name string) ([]byte, bool) {
	s, ok := File(name)
	if !ok {
		return nil, false
	}
	b, err := Marshal(s)
	return b, err == nil
}

// SourceTypes lists the known source types, sorted.
func SourceTypes() []string {
	var out []string
	for t := range sourceTypes {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// Source returns the schema of one source entry of the given type.
func Source(typ string) (map[string]any, bool) {
	f, ok := sourceTypes[typ]
	if !ok {
		return nil, false
	}
	return f(), true
}

func prometheusSource() obj {
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"type", "url"},
		"properties": obj{
			"type": obj{"type": "string", "enum": []any{"prometheus"}, "x-ezdash-label": "Typ"},
			"url":  obj{"type": "string", "x-ezdash-label": "URL"},
			"headers": obj{
				"type":                 "object",
				"additionalProperties": obj{"type": "string"},
				"x-ezdash-secret-keys": SecretKeys,
				"x-ezdash-label":       "Header",
			},
			"timeout": duration("Timeout"),
		},
	}
}

func duration(label string) obj {
	return obj{"type": "string", "pattern": durationPattern, "x-ezdash-label": label}
}

func str(label string) obj { return obj{"type": "string", "x-ezdash-label": label} }

func strList(label string) obj {
	return obj{"type": "array", "items": obj{"type": "string"}, "x-ezdash-label": label}
}

func ezdashFile() obj {
	return obj{
		"title":                "ezDash settings",
		"type":                 "object",
		"additionalProperties": false,
		"properties": obj{
			"title":            str("Titel"),
			"theme":            str("Theme"),
			"default_interval": duration("Standard-Intervall"),
			"auth": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Anmeldung",
				"properties": obj{
					"mode": obj{"type": "string", "enum": []any{"none"}, "x-ezdash-label": "Modus"},
					"proxy": obj{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []any{"trusted"},
						"x-ezdash-label":       "Proxy-Anmeldung",
						"properties": obj{
							"trusted": obj{"type": "array", "minItems": 1, "items": obj{"type": "string"},
								"x-ezdash-label": "Vertrauenswürdige Netze (CIDR)"},
							"user_header":   str("Benutzer-Header"),
							"groups_header": str("Gruppen-Header"),
						},
					},
					"login": obj{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []any{"password_hash"},
						"x-ezdash-label":       "Eingebaute Anmeldung",
						"properties": obj{
							"username": str("Benutzername"),
							"password_hash": obj{"type": "string", "x-ezdash-secret": true,
								"x-ezdash-label": "Passwort-Hash (Secret-Verweis)"},
							"session": duration("Sitzungsdauer"),
						},
					},
					"editors": obj{
						"type":                 "object",
						"additionalProperties": false,
						"x-ezdash-label":       "Bearbeiter",
						"properties": obj{
							"users":  strList("Benutzer"),
							"groups": strList("Gruppen"),
						},
					},
					"public_view": obj{"type": "boolean", "x-ezdash-label": "Öffentliche Ansicht"},
				},
			},
		},
	}
}

func sourcesFile() obj {
	var alts []any
	for _, t := range SourceTypes() {
		s, _ := Source(t)
		alts = append(alts, s)
	}
	return obj{
		"title":                "ezDash sources",
		"type":                 "object",
		"additionalProperties": false,
		"properties": obj{
			"sources": obj{
				"type":                 "object",
				"additionalProperties": obj{"$ref": "#/$defs/source"},
			},
		},
		"$defs": obj{"source": obj{"oneOf": alts}},
	}
}

func dashboardFile() obj {
	return obj{
		"title":                "ezDash dashboard",
		"type":                 "object",
		"additionalProperties": false,
		"properties": obj{
			"pages": obj{"type": "array", "items": obj{"$ref": "#/$defs/page"}},
		},
		"$defs": obj{
			"page": obj{
				"type":                 "object",
				"additionalProperties": false,
				"properties": obj{
					"name":   str("Name"),
					"groups": obj{"type": "array", "items": obj{"$ref": "#/$defs/group"}},
				},
			},
			"group": obj{
				"type":                 "object",
				"additionalProperties": false,
				"properties": obj{
					"name":       str("Name"),
					"show_title": obj{"type": "boolean", "x-ezdash-label": "Titel anzeigen"},
					"tiles":      obj{"type": "array", "items": obj{"$ref": "#/$defs/tile"}},
				},
			},
			"tile": Tile(),
		},
	}
}
