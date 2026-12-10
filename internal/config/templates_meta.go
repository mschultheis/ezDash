package config

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Categories are the allowed values of meta.category, in display order.
var Categories = []string{"infrastructure", "network", "security", "storage", "media",
	"downloads", "home", "monitoring", "productivity", "other"}

// HintClasses are the error classes a template's meta.hints can describe.
var HintClasses = []string{"unreachable", "tls", "redirect", "auth", "forbidden", "login",
	"not_found", "format", "no_value", "server"}

// metaBackends are the allowed values of meta.backend (template families).
var metaBackends = []string{"prometheus", "zabbix", "netdata", "influx", "glances"}

// tplMeta is the optional meta block of a template: catalogue data for the
// integrations view plus defaults for the tile (href, check, hints).
type tplMeta struct {
	Name           string            `yaml:"name"`
	Category       string            `yaml:"category"`
	Icon           string            `yaml:"icon"`
	Href           string            `yaml:"href"`
	Docs           string            `yaml:"docs"`
	ServiceVersion string            `yaml:"service_version"`
	Verified       string            `yaml:"verified"` // live | source | docs
	Family         string            `yaml:"family"`
	Backend        string            `yaml:"backend"`
	Check          *Check            `yaml:"check"`
	Hints          map[string]string `yaml:"hints"`
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// checkMeta validates the meta block of a template.
func checkMeta(m tplMeta) error {
	if m.Category != "" && !contains(Categories, m.Category) {
		return fmt.Errorf("meta.category: unknown category %q", m.Category)
	}
	if m.Verified != "" && m.Verified != "live" && m.Verified != "source" && m.Verified != "docs" {
		return fmt.Errorf("meta.verified: must be live, source or docs")
	}
	if m.Backend != "" && !contains(metaBackends, m.Backend) {
		return fmt.Errorf("meta.backend: unknown backend %q", m.Backend)
	}
	if m.Family != "" && m.Backend == "" {
		return fmt.Errorf("meta.backend: required with family")
	}
	if m.Backend != "" && m.Family == "" {
		return fmt.Errorf("meta.family: required with backend")
	}
	for _, k := range sortedKeys(m.Hints) {
		if !contains(HintClasses, k) {
			return fmt.Errorf("meta.hints.%s: unknown error class", k)
		}
	}
	return nil
}

// metaFields lists the strings of the meta block for templateFields: the
// secret and placeholder checks cover them like tile fields.
func metaFields(m tplMeta) []tplField {
	var fields []tplField
	for _, f := range []struct{ n, v string }{
		{"name", m.Name}, {"category", m.Category}, {"icon", m.Icon}, {"href", m.Href},
		{"docs", m.Docs}, {"service_version", m.ServiceVersion}, {"verified", m.Verified},
		{"family", m.Family}, {"backend", m.Backend},
	} {
		fields = append(fields, tplField{path: "meta." + f.n, value: f.v})
	}
	if m.Check != nil {
		fields = append(fields,
			tplField{path: "meta.check.http", value: m.Check.HTTP},
			tplField{path: "meta.check.tcp", value: m.Check.TCP},
			tplField{path: "meta.check.docker", value: m.Check.Docker},
			tplField{path: "meta.check.kubernetes", value: m.Check.Kubernetes})
	}
	for _, k := range sortedKeys(m.Hints) {
		fields = append(fields, tplField{path: "meta.hints." + k, value: m.Hints[k]})
	}
	return fields
}

// TemplateInfo describes one template for the integrations listing.
type TemplateInfo struct {
	Name string `json:"name"`
	// Title is meta.name, the display name (empty when unset).
	Title          string `json:"title,omitempty"`
	Description    string `json:"description,omitempty"`
	Category       string `json:"category,omitempty"`
	Icon           string `json:"icon,omitempty"`
	Docs           string `json:"docs,omitempty"`
	ServiceVersion string `json:"service_version,omitempty"`
	Verified       string `json:"verified,omitempty"`
	Family         string `json:"family,omitempty"`
	Backend        string `json:"backend,omitempty"`
	// Hints are the template's meta.hints by error class.
	Hints map[string]string `json:"hints,omitempty"`
	// Origin is builtin, user or user-shadows-builtin.
	Origin string      `json:"origin"`
	Params []ParamInfo `json:"params"`
}

// ParamInfo describes one template param.
type ParamInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Default     string `json:"default,omitempty"`
	Required    bool   `json:"required"`
	Secret      bool   `json:"secret"`
}

// ListTemplates returns every built-in and user template (<dir>/widgets),
// sorted by name. A user template shadows the built-in of the same name. A
// file that fails to load yields an error entry instead of failing the list;
// it is not listed.
func ListTemplates(dir string) ([]TemplateInfo, []error) {
	var out []TemplateInfo
	var errs []error
	seen := map[string]bool{}
	add := func(name, origin string, data []byte, file string) {
		t, err := parseTemplate(data)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", file, err))
			return
		}
		out = append(out, templateInfo(name, origin, t))
	}

	entries, err := os.ReadDir(filepath.Join(dir, "widgets"))
	if err != nil && !os.IsNotExist(err) {
		errs = append(errs, fmt.Errorf("widgets: %w", err))
	}
	user := map[string]bool{}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".yaml")
		if !ok || e.IsDir() {
			continue
		}
		file := "widgets/" + e.Name()
		seen[name] = true
		user[name] = true
		if !templateNameRe.MatchString(name) {
			errs = append(errs, fmt.Errorf("%s: invalid template name (use [a-z0-9][a-z0-9-]*)", file))
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, "widgets", e.Name()))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", file, err))
			continue
		}
		origin := "user"
		if _, err := fs.Stat(builtinTemplates, "widgets/"+e.Name()); err == nil {
			origin = "user-shadows-builtin"
		}
		add(name, origin, data, file)
	}

	builtin, _ := fs.ReadDir(builtinTemplates, "widgets")
	for _, e := range builtin {
		name, ok := strings.CutSuffix(e.Name(), ".yaml")
		if !ok || user[name] {
			continue
		}
		data, err := builtinTemplates.ReadFile("widgets/" + e.Name())
		if err != nil {
			errs = append(errs, fmt.Errorf("widgets/%s: %w", e.Name(), err))
			continue
		}
		add(name, "builtin", data, "widgets/"+e.Name())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, errs
}

func templateInfo(name, origin string, t *template) TemplateInfo {
	m := t.Meta
	ti := TemplateInfo{Name: name, Title: m.Name, Hints: m.Hints, Description: t.Description, Category: m.Category, Icon: m.Icon,
		Docs: m.Docs, ServiceVersion: m.ServiceVersion, Verified: m.Verified, Family: m.Family,
		Backend: m.Backend, Origin: origin}
	for _, n := range sortedKeys(t.Params) {
		p := t.Params[n]
		ti.Params = append(ti.Params, ParamInfo{Name: n, Description: p.Description, Default: p.Default,
			Required: p.Required, Secret: p.Secret})
	}
	sort.SliceStable(ti.Params, func(i, j int) bool { return ti.Params[i].Required && !ti.Params[j].Required })
	return ti
}
