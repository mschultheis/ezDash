package config

import (
	"bytes"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
	"gopkg.in/yaml.v3"
)

// templateVersion is the widget template format version this build reads.
const templateVersion = 1

var (
	templateNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	paramNameRe    = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
	placeholderRe  = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)
)

type tplParam struct {
	Required    bool   `yaml:"required"`
	Secret      bool   `yaml:"secret"`
	Default     string `yaml:"default"`
	Description string `yaml:"description"`
}

type tplSource struct {
	Type    string            `yaml:"type"`
	URL     string            `yaml:"url"`
	Headers map[string]string `yaml:"headers"`
	Timeout string            `yaml:"timeout"`
	Token   string            `yaml:"token"`
	// http only.
	BasicAuth   *BasicAuth `yaml:"basic_auth"`
	Login       *rawLogin  `yaml:"login"`
	Method      string     `yaml:"method"`
	Body        string     `yaml:"body"`
	InsecureTLS bool       `yaml:"insecure_tls"`
	Format      string     `yaml:"format"`
	// http and influxdb.
	OAuth2 *rawOAuth2 `yaml:"oauth2"`
	// influxdb only.
	Database string `yaml:"database"`
}

// tplTile is rawTile without id, template and params.
type tplTile struct {
	Title     string       `yaml:"title"`
	Icon      string       `yaml:"icon"`
	Href      string       `yaml:"href"`
	Widget    string       `yaml:"widget"`
	Size      string       `yaml:"size"`
	Check     *Check       `yaml:"check"`
	Values    []tplBinding `yaml:"values"`
	Sparkline bool         `yaml:"sparkline"`
	Series    []tplBinding `yaml:"series"`
	Range     string       `yaml:"range"`
	Interval  string       `yaml:"interval"`
}

// template is a parsed and validated widget template file. It is shared by
// all tiles of one Load and must not be modified after loadTemplate.
type template struct {
	Version     *int                 `yaml:"ezdash_template"`
	Description string               `yaml:"description"`
	Params      map[string]tplParam  `yaml:"params"`
	Sources     map[string]tplSource `yaml:"sources"`
	Meta        tplMeta              `yaml:"meta"`
	Tile        tplTile              `yaml:"tile"`
}

// loadTemplate reads <dir>/widgets/<name>.yaml, falling back to the built-in
// template of that name. It returns (nil, nil) if neither exists.
func loadTemplate(dir, name string) (*template, error) {
	file := "widgets/" + name + ".yaml"
	data, err := os.ReadFile(filepath.Join(dir, "widgets", name+".yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		data, err = builtinTemplates.ReadFile(file)
		if err != nil {
			return nil, nil
		}
	} else if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	t, err := parseTemplate(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return t, nil
}

func parseTemplate(data []byte) (*template, error) {
	// Check the format version before the strict decode, so a newer (or
	// unversioned) template with unknown fields reports the version problem
	// instead of an unknown-field error.
	var probe struct {
		Version *int `yaml:"ezdash_template"`
	}
	if err := yaml.Unmarshal(data, &probe); err != nil {
		return nil, err
	}
	switch {
	case probe.Version == nil:
		return nil, fmt.Errorf("missing ezdash_template (current format version is %d)", templateVersion)
	case *probe.Version > templateVersion:
		return nil, fmt.Errorf("format version %d is newer than supported (%d); update ezDash", *probe.Version, templateVersion)
	case *probe.Version < 1:
		return nil, fmt.Errorf("invalid format version %d", *probe.Version)
	}
	var t template
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	for _, n := range sortedKeys(t.Params) {
		p := t.Params[n]
		if !paramNameRe.MatchString(n) {
			return nil, fmt.Errorf("params.%s: invalid param name (use [a-z_][a-z0-9_]*)", n)
		}
		if p.Required && p.Default != "" {
			return nil, fmt.Errorf("params.%s: required and default are mutually exclusive", n)
		}
	}
	if err := checkMeta(t.Meta); err != nil {
		return nil, err
	}
	if err := checkTemplateText(&t); err != nil {
		return nil, err
	}
	if err := checkHostHeaders(&t); err != nil {
		return nil, err
	}
	if err := checkLoginPathSecrets(&t); err != nil {
		return nil, err
	}
	return &t, nil
}

// tplField is one literal string of a template file, with its path for
// error messages. inSource marks a source's url, token, header value, body,
// basic_auth field or login path/body/header value: the only places a secret
// param may be inserted.
type tplField struct {
	path     string
	value    string
	inSource bool
}

// checkTemplateText enforces that secrets reach a template only through
// params marked secret: true (whose values come from dashboard.yaml). The
// template's own text must not contain secret references, and a secret
// param may only be inserted into a source's url, token or header values,
// never into tile fields or other params' defaults.
func checkTemplateText(t *template) error {
	for _, f := range templateFields(t) {
		if strings.Contains(f.value, "${") {
			return fmt.Errorf("%s: %s", f.path, errSecretFromParam)
		}
		if f.inSource {
			continue
		}
		for _, m := range placeholderRe.FindAllStringSubmatch(f.value, -1) {
			if p, ok := t.Params[m[1]]; ok && p.Secret {
				return fmt.Errorf("%s: param %q is secret and may only be used in sources (url, token, headers, body, basic_auth, login, oauth2)", f.path, m[1])
			}
		}
	}
	return nil
}

const errSecretFromParam = "secret references must come from a param marked secret: true"

// checkAssembledRefs substitutes every template string with the call's param
// values, secret params replaced by "", and rejects any "${" left over. This
// catches references assembled from parts (e.g. a param "$" followed by
// "{EZDASH_SECRET_X}"), whatever the parts came from: defaults, nested
// defaults or values given in dashboard.yaml.
func checkAssembledRefs(t *template, vals map[string]string) error {
	clean := make(map[string]string, len(vals))
	for n, v := range vals {
		if !t.Params[n].Secret {
			clean[n] = v
		}
	}
	for _, f := range templateFields(t) {
		if v, _ := substitute(f.value, clean); strings.Contains(v, "${") {
			return fmt.Errorf("%s: %s", f.path, errSecretFromParam)
		}
	}
	return nil
}

// templateFields lists every literal string of a template that is
// substituted on expansion.
func templateFields(t *template) []tplField {
	var fields []tplField
	add := func(path, v string, inSource bool) {
		fields = append(fields, tplField{path, v, inSource})
	}
	for _, n := range sortedKeys(t.Params) {
		add("params."+n+".default", t.Params[n].Default, false)
	}
	for _, ln := range sortedKeys(t.Sources) {
		s, pre := t.Sources[ln], "sources."+ln+"."
		add(pre+"type", s.Type, false)
		add(pre+"url", s.URL, true)
		add(pre+"timeout", s.Timeout, false)
		add(pre+"token", s.Token, true)
		for _, h := range sortedKeys(s.Headers) {
			add(pre+"headers."+h, s.Headers[h], true)
		}
		add(pre+"method", s.Method, false)
		add(pre+"database", s.Database, false)
		add(pre+"body", s.Body, true)
		if s.BasicAuth != nil {
			add(pre+"basic_auth.user", s.BasicAuth.User, true)
			add(pre+"basic_auth.password", s.BasicAuth.Password, true)
		}
		fields = append(fields, loginFields(pre+"login.", s.Login)...)
		fields = append(fields, oauth2Fields(pre+"oauth2.", s.OAuth2)...)
	}
	tt := t.Tile
	for _, f := range []struct{ n, v string }{
		{"title", tt.Title}, {"icon", tt.Icon}, {"href", tt.Href}, {"widget", tt.Widget},
		{"size", tt.Size}, {"range", tt.Range}, {"interval", tt.Interval},
	} {
		add("tile."+f.n, f.v, false)
	}
	if tt.Check != nil {
		add("tile.check.http", tt.Check.HTTP, false)
		add("tile.check.tcp", tt.Check.TCP, false)
		add("tile.check.docker", tt.Check.Docker, false)
		add("tile.check.kubernetes", tt.Check.Kubernetes, false)
	}
	for _, l := range []struct {
		n  string
		bs []tplBinding
	}{{"values", tt.Values}, {"series", tt.Series}} {
		for i, b := range l.bs {
			pre := fmt.Sprintf("tile.%s[%d].", l.n, i)
			add(pre+"label", b.Label, false)
			add(pre+"source", b.Source, false)
			add(pre+"query", b.Query, false)
			add(pre+"unit", b.Unit, false)
			add(pre+"when", b.When, false)
		}
	}
	return append(fields, metaFields(t.Meta)...)
}

// expandTemplate turns a tile that uses `template:` into an ordinary rawTile
// and adds the template's sources to c.Sources as implicit sources. A tile
// without template is returned unchanged. cache lives for one Load.
func expandTemplate(dir string, c *Config, r secrets.Resolver, rt rawTile, cache map[string]*template) (rawTile, error) {
	if rt.Template == "" {
		if rt.Params != nil {
			return rt, errors.New("params require template")
		}
		return rt, nil
	}
	name := rt.Template
	fail := func(format string, a ...any) (rawTile, error) {
		return rt, fmt.Errorf("template %q: %s", name, fmt.Sprintf(format, a...))
	}
	if !templateNameRe.MatchString(name) {
		return fail("invalid template name (use [a-z0-9][a-z0-9-]*)")
	}
	t, ok := cache[name]
	if !ok {
		var err error
		if t, err = loadTemplate(dir, name); err != nil {
			return fail("%v", err)
		}
		if t == nil {
			return fail("unknown template (looked in widgets/ and built-ins)")
		}
		cache[name] = t
	}
	if rt.Widget != "" || len(rt.Values) > 0 || len(rt.Series) > 0 || rt.Sparkline {
		return fail("widget, values, series and sparkline come from the template")
	}
	vals, err := paramValues(t, rt.Params, r)
	if err != nil {
		return fail("%v", err)
	}
	if err := checkAssembledRefs(t, vals); err != nil {
		return fail("%v", err)
	}
	sub := func(s string) string {
		out, e := substitute(s, vals)
		if e != nil && err == nil {
			err = e
		}
		return out
	}

	// Implicit sources: local name -> global name.
	subst := map[string]tplSource{}
	for _, ln := range sortedKeys(t.Sources) {
		ts := t.Sources[ln]
		s := tplSource{Type: sub(ts.Type), URL: sub(ts.URL), Timeout: sub(ts.Timeout), Token: sub(ts.Token),
			Method: sub(ts.Method), Body: sub(ts.Body), Format: sub(ts.Format), InsecureTLS: ts.InsecureTLS,
			Database: sub(ts.Database)}
		if ts.BasicAuth != nil {
			s.BasicAuth = &BasicAuth{User: sub(ts.BasicAuth.User), Password: sub(ts.BasicAuth.Password)}
		}
		s.Login = substLogin(ts.Login, sub, vals)
		s.OAuth2 = substOAuth2(ts.OAuth2, sub, vals)
		if ts.Headers != nil {
			s.Headers = make(map[string]string, len(ts.Headers))
			for h, v := range ts.Headers {
				if emptyParamRef(v, vals) {
					continue
				}
				s.Headers[h] = sub(v)
			}
		}
		if err != nil {
			return fail("%v", err)
		}
		subst[ln] = s
	}
	if err := checkSecretDestinations(t, vals, subst); err != nil {
		return fail("%v", err)
	}
	local := map[string]string{}
	for _, ln := range sortedKeys(subst) {
		sc, e := implicitSource(name, ln, subst[ln], r)
		if e != nil {
			return fail("sources.%s: %v", ln, e)
		}
		c.Sources[sc.Name] = sc
		local[ln] = sc.Name
	}

	tt := t.Tile
	out := rawTile{ID: rt.ID, Title: sub(tt.Title), Icon: sub(tt.Icon), Href: sub(tt.Href),
		Widget: tt.Widget, Size: sub(tt.Size), Sparkline: tt.Sparkline,
		Range: sub(tt.Range), Interval: sub(tt.Interval),
		Mobile: rt.Mobile, Keywords: rt.Keywords, Template: name, IconColor: rt.IconColor}
	// meta.href and meta.check only fill what the tile leaves empty.
	if out.Href == "" {
		out.Href = sub(t.Meta.Href)
	}
	check := tt.Check
	if check == nil {
		check = t.Meta.Check
	}
	if check != nil {
		out.Check = &Check{HTTP: sub(check.HTTP), TCP: sub(check.TCP),
			Docker: sub(check.Docker), Kubernetes: sub(check.Kubernetes)}
	}
	if len(t.Meta.Hints) > 0 {
		out.Hints = make(map[string]string, len(t.Meta.Hints))
		for k, v := range t.Meta.Hints {
			out.Hints[k] = sub(v)
		}
	}
	bind := func(in []tplBinding) []rawBinding {
		var res []rawBinding
		for _, tb := range in {
			if strings.TrimSpace(sub(tb.When)) == "" && tb.When != "" {
				continue // disabled by when
			}
			b := tb.rawBinding
			b.Label, b.Source, b.Query, b.Unit = sub(b.Label), sub(b.Source), sub(b.Query), sub(b.Unit)
			if g, ok := local[b.Source]; ok {
				b.Source = g
			}
			res = append(res, b)
		}
		return res
	}
	out.Values, out.Series = bind(tt.Values), bind(tt.Series)
	if err != nil {
		return fail("%v", err)
	}
	if err := checkWhenLeft(tt, out); err != nil {
		return fail("%v", err)
	}

	// Overrides from dashboard.yaml are used literally.
	for _, o := range []struct {
		dst *string
		v   string
	}{
		{&out.Title, rt.Title}, {&out.Icon, rt.Icon}, {&out.Href, rt.Href},
		{&out.Size, rt.Size}, {&out.Interval, rt.Interval}, {&out.Range, rt.Range},
	} {
		if o.v != "" {
			*o.dst = o.v
		}
	}
	if rt.Check != nil {
		out.Check = rt.Check
	}
	return out, nil
}

// paramValues resolves the value of every declared param for one call.
// Defaults may contain placeholders of other params; they are substituted in
// one pass against the given values and the raw defaults.
func paramValues(t *template, given map[string]string, r secrets.Resolver) (map[string]string, error) {
	for _, n := range sortedKeys(given) {
		p, ok := t.Params[n]
		if !ok {
			return nil, fmt.Errorf("unknown param %q", n)
		}
		if !p.Secret && strings.Contains(given[n], "${") {
			return nil, fmt.Errorf("param %q: secret references are only allowed in params marked secret: true", n)
		}
	}
	base := map[string]string{}
	for n, p := range t.Params {
		if v, ok := given[n]; ok {
			base[n] = v
		} else {
			base[n] = p.Default
		}
	}
	vals := map[string]string{}
	for _, n := range sortedKeys(t.Params) {
		p := t.Params[n]
		v, ok := given[n]
		switch {
		case ok && (v != "" || !p.Required):
		case p.Required:
			return nil, fmt.Errorf("missing required param %q", n)
		default:
			var err error
			if v, err = substitute(p.Default, base); err != nil {
				return nil, fmt.Errorf("params.%s: default: %w", n, err)
			}
		}
		if p.Secret && v != "" && (!tokenRef.MatchString(v) || r.Check(v) != nil) {
			return nil, fmt.Errorf("param %q must be a secret reference like ${EZDASH_SECRET_NAME}", n)
		}
		vals[n] = v
	}
	return vals, nil
}

// emptyParamRef reports whether s references a param whose value is empty.
// A header that does so is left out of the source, so an unset optional
// secret does not send a bare "Authorization:" or "Bearer " header.
func emptyParamRef(s string, vals map[string]string) bool {
	for _, m := range placeholderRe.FindAllStringSubmatch(s, -1) {
		if v, ok := vals[m[1]]; ok && v == "" {
			return true
		}
	}
	return false
}

// substitute replaces every {{name}} in s in a single pass; inserted values
// are not scanned again.
func substitute(s string, vals map[string]string) (string, error) {
	if !strings.Contains(s, "{{") {
		return s, nil
	}
	var err error
	out := placeholderRe.ReplaceAllStringFunc(s, func(m string) string {
		n := placeholderRe.FindStringSubmatch(m)[1]
		v, ok := vals[n]
		if !ok && err == nil {
			err = fmt.Errorf("unknown placeholder {{%s}}", n)
		}
		return v
	})
	return out, err
}

// implicitSource validates a substituted template source like loadSources
// and names it tpl:<template>:<local>:<hash>, so identical sources from
// several tiles collapse into one. The hash covers only unexpanded strings,
// never secret values (http fields included, see hashHTTP).
func implicitSource(tpl, local string, s tplSource, r secrets.Resolver) (SourceConfig, error) {
	if s.Type == "script" {
		// Scripts run commands on the server; only sources.yaml may define them.
		return SourceConfig{}, errors.New("templates cannot define script sources")
	}
	if !sourceTypes[s.Type] {
		return SourceConfig{}, fmt.Errorf("unknown type %q", s.Type)
	}
	if s.URL == "" {
		return SourceConfig{}, errors.New("url is required")
	}
	if err := r.Check(s.URL); err != nil {
		return SourceConfig{}, fmt.Errorf("url: %w", err)
	}
	for _, h := range sortedKeys(s.Headers) {
		if err := r.Check(s.Headers[h]); err != nil {
			return SourceConfig{}, fmt.Errorf("headers.%s: %w", h, err)
		}
	}
	if err := checkToken(s.Token, r); err != nil {
		return SourceConfig{}, fmt.Errorf("token: %w", err)
	}
	if err := checkBasicAuth(s.Type, s.BasicAuth, s.Headers, r); err != nil {
		return SourceConfig{}, err
	}
	login, err := buildLogin(s.Type, s.Login, r)
	if err != nil {
		return SourceConfig{}, err
	}
	oauth, err := buildOAuth2(s.Type, s.OAuth2, s.Headers, s.Token, s.BasicAuth, s.Login, r)
	if err != nil {
		return SourceConfig{}, err
	}
	if err := checkDatabase(s.Type, s.Database); err != nil {
		return SourceConfig{}, err
	}
	httpOpts, err := implicitHTTP(s, r)
	if err != nil {
		return SourceConfig{}, err
	}
	to, err := parseDur(s.Timeout, 10*time.Second)
	if err != nil {
		return SourceConfig{}, fmt.Errorf("timeout: %w", err)
	}
	h := fnv.New64a()
	fmt.Fprintf(h, "%s|%s|%s|%s", s.Type, s.URL, s.Token, s.Timeout)
	for _, k := range sortedKeys(s.Headers) {
		fmt.Fprintf(h, "|%s=%s", k, s.Headers[k])
	}
	hashHTTP(h, s)
	hashBasicAuth(h, s)
	if s.Database != "" {
		fmt.Fprintf(h, "|database=%s", s.Database)
	}
	hashLogin(h, s.Login)
	hashOAuth2(h, s.OAuth2)
	name := fmt.Sprintf("tpl:%s:%s:%08x", tpl, local, h.Sum64()>>32)
	return SourceConfig{Name: name, Type: s.Type, URL: s.URL, Headers: s.Headers, Timeout: to, Token: s.Token,
		HTTP: httpOpts, BasicAuth: s.BasicAuth, Login: login, OAuth2: oauth, Database: s.Database}, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
