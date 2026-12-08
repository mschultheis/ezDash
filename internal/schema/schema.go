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
//	x-ezdash-readonly: true        the editor shows sources of this type
//	                               but cannot create, change or delete them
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
	// longDurationPattern also takes whole days ("7d"), see
	// config.ParseLongDuration.
	longDurationPattern = `^([0-9]+d|([0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h))+)$`
	templateNamePattern = `^[a-z0-9][a-z0-9-]*$`
	paramNamePattern    = `^[a-z_][a-z0-9_]*$`
	envNamePattern      = `^[A-Z_][A-Z0-9_]*$`
	sizePattern         = `^(s|m|l|xl|[1-8]x[1-6])$`
	mobileSizePattern   = `^(s|m|l|[1-6]x[1-4])$`
	kioskNamePattern    = `^[a-z0-9-]{1,32}$`
	hrefPattern         = `^[hH][tT][tT][pP][sS]?://[^\s/?#]+\S*$`

	// SecretKeys matches header names whose values may only be secret references.
	SecretKeys = `(?i)authorization|token|key|secret|pass|cookie|auth`
)

type obj = map[string]any

// Widgets lists the tile widgets in the order the editor offers them.
var Widgets = []string{"stat", "timeseries", "status", "link", "list"}

// sourceTypes is the table of source types: adding a type is one entry that
// returns the schema of its sources.yaml entry.
var sourceTypes = map[string]func() obj{
	"prometheus": prometheusSource,
	"http":       httpSource,
	"script":     scriptSource,
	"zabbix":     func() obj { return tokenSource("zabbix", true) },
	"netdata":    func() obj { return tokenSource("netdata", false) },
}

// File returns the schema of "ezdash", "sources", "dashboard" or "template"
// (widget template files, widgets/*.yaml).
func File(name string) (map[string]any, bool) {
	var s obj
	switch name {
	case "ezdash":
		s = ezdashFile()
	case "sources":
		s = sourcesFile()
	case "dashboard":
		s = dashboardFile()
	case "template":
		s = templateFile()
	default:
		return nil, false
	}
	s["$schema"] = draft
	s["$id"] = idFmt + name + ".schema.json"
	return s, true
}

// Names lists the schema file names.
func Names() []string { return []string{"dashboard", "ezdash", "sources", "template"} }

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

// source builds the schema of one source type: type, the given properties
// and the required ones besides type.
func source(typ string, props obj, required ...string) obj {
	props["type"] = obj{"type": "string", "enum": []any{typ}, "x-ezdash-label": "Typ"}
	req := []any{"type"}
	for _, r := range required {
		req = append(req, r)
	}
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             req,
		"properties":           props,
	}
}

func headers() obj {
	return obj{
		"type":                 "object",
		"additionalProperties": obj{"type": "string"},
		"x-ezdash-secret-keys": SecretKeys,
		"x-ezdash-label":       "Header",
	}
}

func prometheusSource() obj {
	return source("prometheus", obj{
		"url":     str("URL"),
		"headers": headers(),
		"timeout": duration("Timeout"),
	}, "url")
}

func httpSource() obj {
	return source("http", obj{
		"url":          str("URL"),
		"headers":      headers(),
		"timeout":      duration("Timeout"),
		"method":       obj{"type": "string", "enum": []any{"GET", "POST"}, "x-ezdash-label": "Methode"},
		"body":         str("Body"),
		"insecure_tls": obj{"type": "boolean", "x-ezdash-label": "TLS-Zertifikat nicht prüfen"},
	}, "url")
}

// scriptSource is read-only in the editor: scripts run on the server, so
// they are only configured by hand.
func scriptSource() obj {
	s := source("script", obj{
		"command": str("Skript (in scripts/)"),
		"args":    strList("Argumente"),
		"env": obj{
			"type":                 "object",
			"propertyNames":        obj{"pattern": envNamePattern},
			"additionalProperties": obj{"type": "string"},
			"x-ezdash-label":       "Umgebungsvariablen",
		},
		"timeout": duration("Timeout"),
	}, "command")
	s["x-ezdash-readonly"] = true
	return s
}

// tokenSource is a zabbix or netdata source with an API token.
func tokenSource(typ string, tokenRequired bool) obj {
	req := []string{"url"}
	if tokenRequired {
		req = append(req, "token")
	}
	return source(typ, obj{
		"url":     str("URL"),
		"headers": headers(),
		"timeout": duration("Timeout"),
		"token":   obj{"type": "string", "x-ezdash-secret": true, "x-ezdash-label": "API-Token (Secret-Verweis)"},
	}, req...)
}

func longDuration(label string) obj {
	return obj{"type": "string", "pattern": longDurationPattern, "x-ezdash-label": label}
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
			"title": str("Titel"),
			"theme": obj{
				"x-ezdash-label": "Theme",
				"oneOf": []any{
					obj{"type": "string"},
					obj{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []any{"dark", "light"},
						"properties": obj{
							"dark":  str("Dunkles Theme"),
							"light": str("Helles Theme"),
						},
					},
				},
			},
			"default_interval": duration("Standard-Intervall"),
			"search": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Websuche",
				"properties": obj{
					"url": obj{"type": "string", "pattern": hrefPattern, "x-ezdash-label": "Such-URL (mit {q})"},
				},
			},
			"auth": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Anmeldung",
				"properties": obj{
					"mode": obj{"type": "string", "enum": []any{"none"}, "x-ezdash-label": "Modus"},
					"trusted_proxies": obj{"type": "array", "items": obj{"type": "string"},
						"x-ezdash-label": "Weiterleitende Proxys (CIDR, X-Forwarded-For)"},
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
			"history": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Verlauf",
				"properties": obj{
					"enabled":    obj{"type": "boolean", "x-ezdash-label": "Verlauf speichern"},
					"retention":  longDuration("Aufbewahrung"),
					"raw":        longDuration("Rohdaten"),
					"resolution": longDuration("Auflösung"),
				},
			},
			"metrics": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Metriken",
				"properties": obj{
					"enabled": obj{"type": "boolean", "x-ezdash-label": "Metrik-Endpunkt aktiv"},
					"public":  obj{"type": "boolean", "x-ezdash-label": "Ohne Anmeldung abrufbar"},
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
			"kiosks": obj{
				"type":                 "object",
				"propertyNames":        obj{"pattern": kioskNamePattern},
				"additionalProperties": obj{"$ref": "#/$defs/kiosk"},
				"x-ezdash-label":       "Kiosk-Profile",
			},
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
			"kiosk": obj{
				"type":                 "object",
				"additionalProperties": false,
				"properties": obj{
					"pages":          strList("Seiten"),
					"interval":       duration("Seitenwechsel"),
					"pause":          duration("Pause nach Antippen"),
					"detail_timeout": duration("Detailansicht schließt nach"),
					"rows":           obj{"type": "integer", "minimum": 0, "maximum": 12, "x-ezdash-label": "Zeilen"},
				},
			},
		},
	}
}

// templateSourceTypes are the source types a template may define: all but
// script (the loader refuses script sources from templates).
func templateSourceTypes() []any {
	var out []any
	for _, t := range SourceTypes() {
		if t != "script" {
			out = append(out, t)
		}
	}
	return out
}

// templateFile is the schema of a widget template (widgets/<name>.yaml).
// Template strings may hold {{param}} placeholders, so the tile fields are
// checked without their patterns; widget is used literally. A source type
// must be literal too: the schema lists the allowed types without script.
func templateFile() obj {
	tsrc := obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"type", "url"},
		"properties": obj{
			"type":    obj{"type": "string", "enum": templateSourceTypes(), "x-ezdash-label": "Typ"},
			"url":     str("URL"),
			"headers": headers(),
			"timeout": str("Timeout"),
			"token":   obj{"type": "string", "x-ezdash-label": "API-Token"},
			// http only (the loader rejects them for other types).
			"method":       str("Methode"),
			"body":         str("Body"),
			"insecure_tls": obj{"type": "boolean", "x-ezdash-label": "TLS-Zertifikat nicht prüfen"},
		},
	}
	param := obj{
		"type":                 "object",
		"additionalProperties": false,
		"properties": obj{
			"required":    obj{"type": "boolean", "x-ezdash-label": "Pflicht"},
			"secret":      obj{"type": "boolean", "x-ezdash-label": "Secret (nur Verweise)"},
			"default":     str("Standardwert"),
			"description": str("Beschreibung"),
		},
	}
	return obj{
		"title":                "ezDash widget template",
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"ezdash_template", "tile"},
		"properties": obj{
			"ezdash_template": obj{"type": "integer", "enum": []any{1}, "x-ezdash-label": "Formatversion"},
			"description":     str("Beschreibung"),
			"params": obj{
				"type":                 "object",
				"propertyNames":        obj{"pattern": paramNamePattern},
				"additionalProperties": param,
			},
			"sources": obj{"type": "object", "additionalProperties": tsrc},
			"tile":    templateTile(),
		},
	}
}
