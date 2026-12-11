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
	"strings"

	"github.com/mschultheis/ezdash/internal/config"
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
	httpsPattern        = `^[hH][tT][tT][pP][sS]://[^\s/?#]+\S*$`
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
	"influxdb":   influxSource,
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
	props["type"] = obj{"type": "string", "enum": []any{typ}, "x-ezdash-label": "Type"}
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
		"x-ezdash-label":       "Headers",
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
		"method":       obj{"type": "string", "enum": []any{"GET", "POST"}, "x-ezdash-label": "Method"},
		"body":         str("Body"),
		"insecure_tls": obj{"type": "boolean", "x-ezdash-label": "Skip TLS verification"},
		"format":       obj{"type": "string", "enum": []any{"json", "prometheus"}, "x-ezdash-label": "Response format"},
		"basic_auth":   basicAuth(true),
		"login":        login(duration("Session lifetime")),
		"oauth2":       oauth2(true, duration("Token lifetime")),
	}, "url")
}

// basicAuth is the basic_auth block of an http source. In sources.yaml the
// editor takes only a secret reference as password (secret); in templates
// it is a {{param}}.
func basicAuth(secret bool) obj {
	pw := str("Password")
	if secret {
		pw = obj{"type": "string", "x-ezdash-secret": true, "x-ezdash-label": "Password (secret reference)"}
	}
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"x-ezdash-label":       "Basic authentication",
		"properties": obj{
			"user":     str("User"),
			"password": pw,
		},
	}
}

// login is the session login block of an http source; ttl is its schema
// (a duration in sources.yaml, any string in templates).
func login(ttl obj) obj {
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"path", "session", "send_as"},
		"x-ezdash-label":       "Session login",
		"properties": obj{
			"path":    str("Login path"),
			"method":  obj{"type": "string", "enum": []any{"GET", "POST"}, "x-ezdash-label": "Login method"},
			"body":    str("Login body"),
			"headers": headers(),
			"session": str("Session id (JSON path)"),
			"send_as": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Send session as",
				"properties": obj{
					"header": str("Header"),
					"query":  str("Query parameter"),
					"prefix": str("Header value prefix"),
				},
				// exactly one of header or query
				"oneOf": []any{obj{"required": []any{"header"}}, obj{"required": []any{"query"}}},
			},
			"ttl": ttl,
			"logout": obj{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []any{"path"},
				"x-ezdash-label":       "Logout",
				"properties": obj{
					"path":   str("Logout path"),
					"method": obj{"type": "string", "enum": []any{"GET", "POST", "DELETE"}, "x-ezdash-label": "Logout method"},
				},
			},
		},
	}
}

// oauth2 is the oauth2 block of an http or influxdb source; ttl is its
// schema (a duration in sources.yaml, any string in templates). In
// sources.yaml the credential fields take only secret references (secret);
// in templates they are {{params}}.
func oauth2(secret bool, ttl obj) obj {
	cred := func(label string) obj {
		if secret {
			return obj{"type": "string", "x-ezdash-secret": true, "x-ezdash-label": label + " (secret reference)"}
		}
		return str(label)
	}
	grant := obj{"type": "string", "x-ezdash-label": "Grant",
		"enum": []any{"client_credentials", "token_exchange", "jwt_bearer",
			"urn:ietf:params:oauth:grant-type:token-exchange", "urn:ietf:params:oauth:grant-type:jwt-bearer"}}
	clientAuth := obj{"type": "string", "enum": []any{"basic", "post", "jwt", "none"}, "x-ezdash-label": "Client authentication"}
	if !secret {
		grant, clientAuth = str("Grant"), str("Client authentication")
	}
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"token_url"},
		"x-ezdash-label":       "OAuth2 / workload identity",
		"properties": obj{
			"token_url":            str("Token endpoint URL"),
			"grant":                grant,
			"client_id":            str("Client ID"),
			"client_auth":          clientAuth,
			"client_secret":        cred("Client secret"),
			"client_assertion":     cred("Client assertion"),
			"subject_token":        cred("Subject token"),
			"subject_token_type":   str("Subject token type"),
			"requested_token_type": str("Requested token type"),
			"assertion":            cred("Assertion"),
			"scope":                str("Scope"),
			"audience":             str("Audience"),
			"resource":             str("Resource"),
			"params": obj{
				"type":                 "object",
				"additionalProperties": obj{"type": "string"},
				"x-ezdash-label":       "Extra token request parameters",
			},
			"ttl":          ttl,
			"insecure_tls": obj{"type": "boolean", "x-ezdash-label": "Skip TLS verification (token endpoint)"},
			"allow_http":   obj{"type": "boolean", "x-ezdash-label": "Allow http token endpoint"},
		},
	}
}

// scriptSource is read-only in the editor: scripts run on the server, so
// they are only configured by hand.
func scriptSource() obj {
	s := source("script", obj{
		"command": str("Script (in scripts/)"),
		"args":    strList("Arguments"),
		"env": obj{
			"type":                 "object",
			"propertyNames":        obj{"pattern": envNamePattern},
			"additionalProperties": obj{"type": "string"},
			"x-ezdash-label":       "Environment variables",
		},
		"timeout": duration("Timeout"),
	}, "command")
	s["x-ezdash-readonly"] = true
	return s
}

// influxSource is an influxdb source: an optional token or basic_auth and the
// database to query.
func influxSource() obj {
	return source("influxdb", obj{
		"url":        str("URL"),
		"headers":    headers(),
		"timeout":    duration("Timeout"),
		"database":   str("Database"),
		"token":      obj{"type": "string", "x-ezdash-secret": true, "x-ezdash-label": "API token (secret reference)"},
		"basic_auth": basicAuth(true),
		"oauth2":     oauth2(true, duration("Token lifetime")),
	}, "url")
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
		"token":   obj{"type": "string", "x-ezdash-secret": true, "x-ezdash-label": "API token (secret reference)"},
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
			"title": str("Title"),
			"theme": obj{
				"x-ezdash-label": "Theme",
				"oneOf": []any{
					obj{"type": "string"},
					obj{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []any{"dark", "light"},
						"properties": obj{
							"dark":  str("Dark theme"),
							"light": str("Light theme"),
						},
					},
				},
			},
			"default_interval": duration("Default interval"),
			"language":         obj{"type": "string", "enum": []any{"auto", "en", "de"}, "x-ezdash-label": "Language"},
			"icon_style":       obj{"type": "string", "enum": []any{"mono", "brand"}, "x-ezdash-label": "Icon style"},
			"icons": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Icons",
				"properties": obj{
					"remote":      obj{"type": "boolean", "x-ezdash-label": "Fetch icons from the internet"},
					"remote_base": obj{"type": "string", "pattern": httpsPattern, "x-ezdash-label": "Icon source URL"},
				},
			},
			"search": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Web search",
				"properties": obj{
					"url": obj{"type": "string", "pattern": hrefPattern, "x-ezdash-label": "Search URL (with {q})"},
				},
			},
			"auth": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Sign-in",
				"properties": obj{
					"mode": obj{"type": "string", "enum": []any{"none"}, "x-ezdash-label": "Mode"},
					"trusted_proxies": obj{"type": "array", "items": obj{"type": "string"},
						"x-ezdash-label": "Forwarding proxies (CIDR, X-Forwarded-For)"},
					"proxy": obj{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []any{"trusted"},
						"x-ezdash-label":       "Proxy sign-in",
						"properties": obj{
							"trusted": obj{"type": "array", "minItems": 1, "items": obj{"type": "string"},
								"x-ezdash-label": "Trusted networks (CIDR)"},
							"user_header":   str("User header"),
							"groups_header": str("Groups header"),
						},
					},
					"login": obj{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []any{"password_hash"},
						"x-ezdash-label":       "Built-in login",
						"properties": obj{
							"username": str("User name"),
							"password_hash": obj{"type": "string", "x-ezdash-secret": true,
								"x-ezdash-label": "Password hash (secret reference)"},
							"session": duration("Session length"),
						},
					},
					"oidc": obj{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []any{"issuer", "client_id"},
						"x-ezdash-label":       "OpenID Connect sign-in",
						"properties": obj{
							"issuer":    obj{"type": "string", "pattern": "^https?://", "x-ezdash-label": "Issuer URL"},
							"client_id": str("Client ID"),
							"client_secret": obj{"type": "string", "x-ezdash-secret": true,
								"x-ezdash-label": "Client secret (secret reference)"},
							"redirect_url":             obj{"type": "string", "pattern": "^https?://", "x-ezdash-label": "Redirect URL (optional)"},
							"scopes":                   strList("Scopes"),
							"username_claim":           str("Username claim"),
							"groups_claim":             str("Groups claim"),
							"button_label":             obj{"type": "string", "maxLength": 64, "x-ezdash-label": "Button label"},
							"session":                  duration("Session length"),
							"provider_logout":          obj{"type": "boolean", "x-ezdash-label": "Also sign out at the provider"},
							"post_logout_redirect_url": obj{"type": "string", "pattern": "^https?://", "x-ezdash-label": "Post-logout redirect URL"},
						},
					},
					"editors": obj{
						"type":                 "object",
						"additionalProperties": false,
						"x-ezdash-label":       "Editors",
						"properties": obj{
							"users":  strList("Users"),
							"groups": strList("Groups"),
						},
					},
					"public_view": obj{"type": "boolean", "x-ezdash-label": "Public view"},
				},
			},
			"history": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "History",
				"properties": obj{
					"enabled":    obj{"type": "boolean", "x-ezdash-label": "Record history"},
					"retention":  longDuration("Retention"),
					"raw":        longDuration("Raw data"),
					"resolution": longDuration("Resolution"),
				},
			},
			"metrics": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Metrics",
				"properties": obj{
					"enabled": obj{"type": "boolean", "x-ezdash-label": "Metrics endpoint enabled"},
					"public":  obj{"type": "boolean", "x-ezdash-label": "Readable without sign-in"},
				},
			},
			"discovery": discoverySchema(),
		},
	}
}

// discoverySchema is the discovery section of ezdash.yaml (spec §6.4/§6.5).
func discoverySchema() obj {
	kinds := make([]any, len(config.KubeKinds))
	for i, k := range config.KubeKinds {
		kinds[i] = k
	}
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"x-ezdash-label":       "Discovery",
		"properties": obj{
			"interval":    duration("Poll interval"),
			"stale_after": duration("Mark stale after"),
			"kubernetes": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Kubernetes",
				"properties": obj{
					"enabled":    obj{"type": "boolean", "x-ezdash-label": "Enabled (in-cluster)"},
					"namespaces": strList("Namespaces (empty: all)"),
					"kinds": obj{"type": "array", "items": obj{"type": "string", "enum": kinds},
						"x-ezdash-label": "Kinds"},
					"health_interval": duration("Health interval"),
				},
			},
			"docker": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Docker",
				"properties": obj{
					"enabled":         obj{"type": "boolean", "x-ezdash-label": "Enabled"},
					"endpoint":        obj{"type": "string", "pattern": `^(unix:///\S+|tcp://\S+)$`, "x-ezdash-label": "Endpoint"},
					"health_interval": duration("Health interval"),
				},
			},
			"secrets": obj{
				"type":                 "object",
				"additionalProperties": false,
				"x-ezdash-label":       "Secrets for discovered tiles",
				"properties": obj{
					"allow": obj{
						"type":           "array",
						"x-ezdash-label": "Allowed secrets",
						"items": obj{
							"type":                 "object",
							"additionalProperties": false,
							"required":             []any{"secret", "hosts"},
							"properties": obj{
								"secret": obj{"type": "string", "pattern": `^EZDASH_SECRET_[A-Za-z0-9_]+$`,
									"x-ezdash-label": "Secret name"},
								"hosts": obj{"type": "array", "minItems": 1, "items": obj{"type": "string"},
									"x-ezdash-label": "Hosts (host or host:port)"},
								"namespaces": strList("Namespaces (Kubernetes only)"),
							},
						},
					},
				},
			},
			"homepage_compat": obj{"type": "boolean", "x-ezdash-label": "Read Homepage labels"},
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
				"x-ezdash-label":       "Kiosk profiles",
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
					"show_title": obj{"type": "boolean", "x-ezdash-label": "Show title"},
					"tiles":      obj{"type": "array", "items": obj{"$ref": "#/$defs/tile"}},
				},
			},
			"tile": Tile(),
			"kiosk": obj{
				"type":                 "object",
				"additionalProperties": false,
				"properties": obj{
					"pages":          strList("Pages"),
					"interval":       duration("Page change"),
					"pause":          duration("Pause after tap"),
					"detail_timeout": duration("Detail view closes after"),
					"rows":           obj{"type": "integer", "minimum": 0, "maximum": 12, "x-ezdash-label": "Lines"},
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
			"type":    obj{"type": "string", "enum": templateSourceTypes(), "x-ezdash-label": "Type"},
			"url":     str("URL"),
			"headers": headers(),
			"timeout": str("Timeout"),
			"token":   obj{"type": "string", "x-ezdash-label": "API token"},
			// http only (the loader rejects them for other types).
			"method":       str("Method"),
			"body":         str("Body"),
			"insecure_tls": obj{"type": "boolean", "x-ezdash-label": "Skip TLS verification"},
			"format":       str("Response format"),
			"basic_auth":   basicAuth(false),
			"login":        login(str("Session lifetime")),
			// http and influxdb.
			"oauth2": oauth2(false, str("Token lifetime")),
			// influxdb only.
			"database": str("Database"),
		},
	}
	param := obj{
		"type":                 "object",
		"additionalProperties": false,
		"properties": obj{
			"required":    obj{"type": "boolean", "x-ezdash-label": "Required"},
			"secret":      obj{"type": "boolean", "x-ezdash-label": "Secret (references only)"},
			"default":     str("Default value"),
			"description": str("Description"),
		},
	}
	return obj{
		"title":                "ezDash widget template",
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"ezdash_template", "tile"},
		"properties": obj{
			"ezdash_template": obj{"type": "integer", "enum": []any{1}, "x-ezdash-label": "Format version"},
			"description":     str("Description"),
			"params": obj{
				"type":                 "object",
				"propertyNames":        obj{"pattern": paramNamePattern},
				"additionalProperties": param,
			},
			"sources": obj{"type": "object", "additionalProperties": tsrc},
			"meta":    templateMeta(),
			"tile":    templateTile(),
		},
	}
}

// templateMeta is the schema of a template's meta block. Strings may hold
// {{param}} placeholders (href, check, hints), so they carry no patterns.
func templateMeta() obj {
	enum := func(label string, vals []string) obj {
		var e []any
		for _, v := range vals {
			e = append(e, v)
		}
		return obj{"type": "string", "enum": e, "x-ezdash-label": label}
	}
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"x-ezdash-label":       "Metadata",
		"properties": obj{
			"name":            str("Name"),
			"category":        enum("Category", config.Categories),
			"icon":            str("Icon"),
			"href":            str("Link"),
			"docs":            str("Documentation URL"),
			"service_version": str("Service version"),
			"verified":        enum("Verification", []string{"live", "source", "docs"}),
			"family":          str("Family"),
			"backend":         enum("Backend", []string{"prometheus", "zabbix", "netdata", "influx", "glances"}),
			"check":           checkSchema(false),
			"hints": obj{
				"type":                 "object",
				"propertyNames":        obj{"pattern": "^(" + strings.Join(config.HintClasses, "|") + ")$"},
				"additionalProperties": obj{"type": "string"},
				"x-ezdash-label":       "Error hints",
			},
		},
	}
}
