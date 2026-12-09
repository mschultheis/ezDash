package config

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
)

// Discovery defaults (spec §6.4).
const (
	defaultDiscoveryInterval = 60 * time.Second
	defaultStaleAfter        = 10 * time.Minute
	defaultKubeHealth        = 30 * time.Second
	defaultDockerHealth      = 15 * time.Second
	defaultDockerEndpoint    = "unix:///var/run/docker.sock"

	// DefaultDiscoveredGroup is the group of discovered tiles without one.
	DefaultDiscoveredGroup = "Discovered"
)

// KubeKinds are the Kubernetes object kinds discovery can read.
var KubeKinds = []string{"ingress", "ingressroute", "service"}

var (
	secretEnvName = regexp.MustCompile(`^EZDASH_SECRET_[A-Za-z0-9_]+$`)
	anyRefRe      = regexp.MustCompile(`\$\{[^}]*\}`)
	digitsRe      = regexp.MustCompile(`^[0-9]+$`)
	hostNameRe    = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)
	// namespaceRe is a Kubernetes namespace name (DNS label).
	namespaceRe = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
)

type rawDiscovery struct {
	Interval   string `yaml:"interval"`
	StaleAfter string `yaml:"stale_after"`
	Kubernetes struct {
		Enabled        bool     `yaml:"enabled"`
		Namespaces     []string `yaml:"namespaces"`
		Kinds          []string `yaml:"kinds"`
		HealthInterval string   `yaml:"health_interval"`
	} `yaml:"kubernetes"`
	Docker struct {
		Enabled        bool   `yaml:"enabled"`
		Endpoint       string `yaml:"endpoint"`
		HealthInterval string `yaml:"health_interval"`
	} `yaml:"docker"`
	Secrets struct {
		Allow []struct {
			Secret     string   `yaml:"secret"`
			Hosts      []string `yaml:"hosts"`
			Namespaces []string `yaml:"namespaces"`
		} `yaml:"allow"`
	} `yaml:"secrets"`
	HomepageCompat bool `yaml:"homepage_compat"`
}

// buildDiscovery validates the discovery section and applies defaults.
func buildDiscovery(r rawDiscovery) (Discovery, error) {
	const pre = "ezdash.yaml: discovery."
	d := Discovery{HomepageCompat: r.HomepageCompat,
		Kubernetes: KubeDiscovery{Enabled: r.Kubernetes.Enabled, Namespaces: r.Kubernetes.Namespaces},
		Docker:     DockerDiscovery{Enabled: r.Docker.Enabled, Endpoint: r.Docker.Endpoint}}
	var err error
	for _, f := range []struct {
		key string
		raw string
		def time.Duration
		dst *time.Duration
	}{
		{"interval", r.Interval, defaultDiscoveryInterval, &d.Interval},
		{"stale_after", r.StaleAfter, defaultStaleAfter, &d.StaleAfter},
		{"kubernetes.health_interval", r.Kubernetes.HealthInterval, defaultKubeHealth, &d.Kubernetes.HealthInterval},
		{"docker.health_interval", r.Docker.HealthInterval, defaultDockerHealth, &d.Docker.HealthInterval},
	} {
		if *f.dst, err = parseDur(f.raw, f.def); err != nil {
			return d, fmt.Errorf("%s%s: %w", pre, f.key, err)
		}
	}
	if err := checkNamespaces(d.Kubernetes.Namespaces); err != nil {
		return d, fmt.Errorf("%skubernetes.namespaces: %w", pre, err)
	}
	d.Kubernetes.Kinds = r.Kubernetes.Kinds
	if len(d.Kubernetes.Kinds) == 0 {
		d.Kubernetes.Kinds = slices.Clone(KubeKinds)
	}
	for _, k := range d.Kubernetes.Kinds {
		if !slices.Contains(KubeKinds, k) {
			return d, fmt.Errorf("%skubernetes.kinds: unknown kind %q (use %s)", pre, k, strings.Join(KubeKinds, ", "))
		}
	}
	if d.Docker.Endpoint == "" {
		d.Docker.Endpoint = defaultDockerEndpoint
	}
	if u, err := url.Parse(d.Docker.Endpoint); err != nil ||
		!(u.Scheme == "unix" && u.Path != "" || u.Scheme == "tcp" && u.Host != "") {
		return d, fmt.Errorf("%sdocker.endpoint: must be unix:///path or tcp://host:port", pre)
	}
	seen := map[string]bool{}
	for i, a := range r.Secrets.Allow {
		p := fmt.Sprintf("%ssecrets.allow[%d].", pre, i)
		if !secretEnvName.MatchString(a.Secret) {
			return d, fmt.Errorf("%ssecret: must be a name like EZDASH_SECRET_NAME", p)
		}
		if seen[a.Secret] {
			return d, fmt.Errorf("%ssecret: %s is listed twice", p, a.Secret)
		}
		seen[a.Secret] = true
		if len(a.Hosts) == 0 {
			return d, fmt.Errorf("%shosts: at least one host is required", p)
		}
		for _, h := range a.Hosts {
			if err := checkAllowHost(h); err != nil {
				return d, fmt.Errorf("%shosts: %q: %w", p, h, err)
			}
		}
		if err := checkNamespaces(a.Namespaces); err != nil {
			return d, fmt.Errorf("%snamespaces: %w", p, err)
		}
		d.Allow = append(d.Allow, SecretAllow{Secret: a.Secret, Hosts: a.Hosts, Namespaces: a.Namespaces})
	}
	return d, nil
}

// checkNamespaces accepts Kubernetes namespace names only.
func checkNamespaces(nss []string) error {
	for _, ns := range nss {
		if !namespaceRe.MatchString(ns) {
			return fmt.Errorf("invalid namespace %q", ns)
		}
	}
	return nil
}

// checkAllowHost accepts an ASCII host name, an IP address (IPv6 bare or in
// brackets) or either with :port. Wildcards, non-ASCII names and anything
// else that could never match a URL host are rejected.
func checkAllowHost(h string) error {
	host := h
	if hp, port, err := net.SplitHostPort(h); err == nil {
		if n, err := strconv.Atoi(port); err != nil || !digitsRe.MatchString(port) || n < 1 || n > 65535 {
			return errors.New("invalid port")
		}
		host = hp
	} else if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		host = h[1 : len(h)-1]
		if ip := net.ParseIP(host); ip == nil || ip.To4() != nil {
			return errors.New("brackets are only for IPv6 addresses")
		}
	}
	if net.ParseIP(host) != nil || hostNameRe.MatchString(host) {
		return nil
	}
	return errors.New("must be a host name (ASCII letters, digits, '-' and '.'), an IP address, or either with :port; no scheme, path or wildcard")
}

// hostAllowed reports whether u's host matches one of hosts: host names
// compare ASCII case-insensitively; an entry with a port also needs the same
// explicit port in u.
func hostAllowed(hosts []string, u *url.URL) bool {
	for _, h := range hosts {
		if hn, port, err := net.SplitHostPort(h); err == nil {
			if asciiEqualFold(hn, u.Hostname()) && port == u.Port() {
				return true
			}
			continue
		}
		if asciiEqualFold(strings.Trim(h, "[]"), u.Hostname()) {
			return true
		}
	}
	return false
}

// MergeDiscovered returns a copy of base with the discovered tiles placed
// (spec §6.2) and one status per item, in item order. base is not changed.
// Invalid items are skipped with an error in their status; a tile of
// dashboard.yaml with the same id wins over a discovered one. Secret
// references in params must be allowed by discovery.secrets.allow (§6.5).
// dir is the config directory (for widgets/).
func MergeDiscovered(base *Config, dir string, r secrets.Resolver, items []DiscoveredTile) (*Config, []DiscoveredStatus) {
	c := copyConfig(base)
	status := make([]DiscoveredStatus, len(items))
	fileIDs := map[string]bool{}
	for _, p := range c.Pages {
		for _, g := range p.Groups {
			for _, t := range g.Tiles {
				fileIDs[t.ID] = true
			}
		}
	}
	byID := map[string][]int{}
	for i, d := range items {
		status[i] = DiscoveredStatus{Ref: d.Ref, ID: d.ID, Stale: d.Stale}
		if fileIDs[d.ID] {
			status[i].State = DiscoveredStateOverridden
			continue
		}
		byID[d.ID] = append(byID[d.ID], i)
	}
	for id, idx := range byID {
		if len(idx) < 2 {
			continue
		}
		refs := make([]string, len(idx))
		for k, i := range idx {
			refs[k] = items[i].Ref.String()
		}
		for _, i := range idx {
			status[i].State = DiscoveredStateSkipped
			status[i].Error = fmt.Sprintf("duplicate id %q (used by %s)", id, strings.Join(refs, ", "))
		}
	}

	type placed struct {
		tile  Tile
		order int
	}
	var accepted []placed
	var targets placement
	tpls := map[string]*template{}
	for i, d := range items {
		if status[i].State != "" {
			continue
		}
		t, err := buildDiscovered(c, dir, r, d, tpls)
		if err != nil {
			status[i].State, status[i].Error = DiscoveredStateSkipped, err.Error()
			continue
		}
		status[i].State = DiscoveredStateTile
		accepted = append(accepted, placed{t, d.Order})
		targets.add(d.Page, d.Group, len(accepted)-1)
	}
	if len(accepted) == 0 {
		return c, status
	}

	// New pages and groups are created in name order, so the layout does
	// not depend on the order providers list their objects. Inside a group
	// tiles sort by order, then title, then id.
	slices.SortFunc(targets.keys, func(a, b target) int {
		return cmp.Or(strings.Compare(a.page, b.page), strings.Compare(a.group, b.group))
	})
	for _, key := range targets.keys {
		idx := targets.items[key]
		slices.SortStableFunc(idx, func(a, b int) int {
			x, y := accepted[a], accepted[b]
			return cmp.Or(cmp.Compare(x.order, y.order), strings.Compare(x.tile.Title, y.tile.Title),
				strings.Compare(x.tile.ID, y.tile.ID))
		})
		tiles := make([]Tile, len(idx))
		for k, i := range idx {
			tiles[k] = accepted[i].tile
		}
		c.place(key, tiles)
	}
	return c, status
}

// placement collects accepted tile indexes per (page, group) target.
type placement struct {
	keys  []target
	items map[target][]int
}

type target struct{ page, group string }

func (p *placement) add(page, group string, i int) {
	if p.items == nil {
		p.items = map[target][]int{}
	}
	if group == "" {
		group = DefaultDiscoveredGroup
	}
	k := target{page, group}
	if _, ok := p.items[k]; !ok {
		p.keys = append(p.keys, k)
	}
	p.items[k] = append(p.items[k], i)
}

// place appends tiles to group k.group of page k.page ("" = the first page),
// creating the page at the end and the group at the end of the page if they
// do not exist.
func (c *Config) place(k target, tiles []Tile) {
	pi := -1
	if k.page == "" && len(c.Pages) > 0 {
		pi = 0
	} else {
		for i, p := range c.Pages {
			if p.Name == k.page {
				pi = i
				break
			}
		}
	}
	if pi < 0 {
		name := k.page
		if name == "" {
			name = DefaultDiscoveredGroup
		}
		c.Pages = append(c.Pages, Page{Name: name})
		pi = len(c.Pages) - 1
	}
	p := &c.Pages[pi]
	for gi := range p.Groups {
		if p.Groups[gi].Name == k.group {
			p.Groups[gi].Tiles = append(p.Groups[gi].Tiles, tiles...)
			return
		}
	}
	p.Groups = append(p.Groups, Group{Name: k.group, ShowTitle: true, Tiles: tiles})
}

// copyConfig copies c deeply enough that MergeDiscovered can add sources,
// pages, groups and tiles without changing c.
func copyConfig(c *Config) *Config {
	cc := *c
	cc.Sources = maps.Clone(c.Sources)
	if cc.Sources == nil {
		cc.Sources = map[string]SourceConfig{}
	}
	cc.Pages = slices.Clone(c.Pages)
	for pi := range cc.Pages {
		p := &cc.Pages[pi]
		p.Groups = slices.Clone(p.Groups)
		for gi := range p.Groups {
			p.Groups[gi].Tiles = slices.Clone(p.Groups[gi].Tiles)
		}
	}
	return &cc
}

// buildDiscovered validates d and expands it into a tile like a
// dashboard.yaml tile; on success the tile's implicit sources are added to
// c.Sources.
func buildDiscovered(c *Config, dir string, r secrets.Resolver, d DiscoveredTile, tpls map[string]*template) (Tile, error) {
	set := c.Settings.Discovery
	if d.ID == "" {
		return Tile{}, errors.New("id is required")
	}
	if d.Ref.Provider == ProviderKubernetes && len(set.Kubernetes.Namespaces) > 0 &&
		!slices.Contains(set.Kubernetes.Namespaces, d.Ref.Namespace) {
		return Tile{}, fmt.Errorf("namespace %q is not in discovery.kubernetes.namespaces", d.Ref.Namespace)
	}
	plain := []string{d.ID, d.Page, d.Group, d.Title, d.Icon, d.Description, d.Href, d.Size, d.Template}
	if d.Check != nil {
		plain = append(plain, d.Check.HTTP, d.Check.TCP, d.Check.Docker, d.Check.Kubernetes)
	}
	for _, v := range plain {
		if strings.Contains(v, "${") {
			return Tile{}, errors.New("secret references are only allowed in template params")
		}
	}
	allow, err := allowedRefs(set.Allow, d)
	if err != nil {
		return Tile{}, err
	}

	rt := rawTile{ID: d.ID, Title: d.Title, Icon: d.Icon, Href: d.Href, Size: d.Size,
		Template: d.Template, Params: maps.Clone(d.Params)}
	// Check precedence (spec §6.6): an explicit check label, then the
	// platform health, then the template's meta.check (filled by the
	// expansion only if rt.Check is nil).
	switch {
	case d.Check != nil:
		ch := *d.Check
		rt.Check = &ch
	case !d.NoCheck && d.HealthRef != "":
		if rt.Check, err = platformCheck(d.HealthRef); err != nil {
			return Tile{}, err
		}
	}
	if d.Template == "" {
		rt.Widget = "link"
	}
	// Expand against an empty source set first, so the tile's own implicit
	// sources can be checked before they reach the config.
	own := &Config{Settings: c.Settings, Sources: map[string]SourceConfig{}}
	if rt, err = expandTemplate(dir, own, r, rt, tpls); err != nil {
		return Tile{}, err
	}
	for _, name := range sortedKeys(own.Sources) {
		if err := checkSourceRefs(own.Sources[name], allow); err != nil {
			return Tile{}, err
		}
	}
	// Bindings may only read the tile's own implicit sources: a label
	// author must not reach a (credentialed) source of sources.yaml or of
	// another tile, e.g. through a template param used as source name.
	for _, b := range slices.Concat(rt.Values, rt.Series) {
		if _, ok := own.Sources[b.Source]; !ok {
			return Tile{}, fmt.Errorf("discovered tiles may only use their template's own sources, not %q", b.Source)
		}
	}
	// Implicit source names carry a short hash; a crafted tile could
	// collide with an existing source and replace it.
	for _, name := range sortedKeys(own.Sources) {
		if old, ok := c.Sources[name]; ok && !reflect.DeepEqual(old, own.Sources[name]) {
			return Tile{}, fmt.Errorf("source %q collides with an existing source", name)
		}
	}
	t, err := buildTile(own, rt, d.ID)
	if err != nil && d.Template != "" {
		err = fmt.Errorf("template %q: %w", d.Template, err)
	}
	if err != nil {
		return Tile{}, err
	}
	if d.NoCheck {
		t.Check = nil
	}
	maps.Copy(c.Sources, own.Sources)
	ref := d.Ref
	t.Discovered, t.Stale, t.Description = &ref, d.Stale, d.Description
	return t, nil
}

// allowedRefs checks every secret reference in d's params against the allow
// list (name and namespace) and returns the matching entries by reference.
// Plain values in secret params are rejected later by the template
// expansion.
func allowedRefs(allow []SecretAllow, d DiscoveredTile) (map[string]SecretAllow, error) {
	out := map[string]SecretAllow{}
	for _, n := range sortedKeys(d.Params) {
		for _, ref := range anyRefRe.FindAllString(d.Params[n], -1) {
			body := ref[2 : len(ref)-1]
			if strings.HasPrefix(body, "file:") {
				return nil, fmt.Errorf("param %q: ${file:...} references are not accepted from discovery", n)
			}
			i := slices.IndexFunc(allow, func(a SecretAllow) bool { return a.Secret == body })
			if i < 0 {
				return nil, fmt.Errorf("param %q: secret %s is not in discovery.secrets.allow", n, safeRefName(body))
			}
			a := allow[i]
			if len(a.Namespaces) > 0 && (d.Ref.Provider != ProviderKubernetes || !slices.Contains(a.Namespaces, d.Ref.Namespace)) {
				return nil, fmt.Errorf("param %q: secret %s is not allowed for %s", n, body, d.Ref)
			}
			out[ref] = a
		}
	}
	return out, nil
}

// safeRefName echoes a reference name only if it looks like a secret name,
// so arbitrary label text never reaches errors.
func safeRefName(body string) string {
	if secretEnvName.MatchString(body) {
		return body
	}
	return "${...}"
}

// checkSourceRefs fails if s carries a secret reference whose allow entry
// does not list the host of s's url. All of s's fields are scanned, so no
// field can carry a secret past the check.
func checkSourceRefs(s SourceConfig, allow map[string]SecretAllow) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	refs := anyRefRe.FindAllString(string(data), -1)
	if len(refs) == 0 {
		return nil
	}
	u, err := url.Parse(s.URL)
	if err != nil || u.Host == "" {
		return errors.New("a source that uses a secret needs an absolute url")
	}
	for _, ref := range refs {
		a, ok := allow[ref]
		if !ok {
			return errors.New("source carries a secret reference that is not allowed")
		}
		if !hostAllowed(a.Hosts, u) {
			return fmt.Errorf("secret %s may not be sent to %s (not in its discovery.secrets.allow hosts)", a.Secret, u.Host)
		}
	}
	return nil
}

// PinCheck is the check a copy of d in dashboard.yaml keeps: the explicit
// check label, else the platform health (docker/kubernetes), else nil (no
// check, or check=none).
func (d DiscoveredTile) PinCheck() *Check {
	switch {
	case d.Check != nil:
		c := *d.Check
		return &c
	case d.NoCheck || d.HealthRef == "":
		return nil
	}
	c, err := platformCheck(d.HealthRef)
	if err != nil {
		return nil
	}
	return c
}

// platformCheck turns a provider's HealthRef into the tile's check.
func platformCheck(ref string) (*Check, error) {
	if name, ok := strings.CutPrefix(ref, "docker:"); ok {
		return &Check{Docker: name}, nil
	}
	if svc, ok := strings.CutPrefix(ref, "k8s:"); ok {
		return &Check{Kubernetes: svc}, nil
	}
	return nil, fmt.Errorf("unknown health reference %q", ref)
}

var (
	// containerNameRe is Docker's container name rule.
	containerNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	// kubeServiceRe is <namespace>/<service>, both DNS labels.
	kubeServiceRe = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?/[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
)

// checkCheck validates a tile check: exactly one kind, and the syntax of
// the docker and kubernetes references.
func checkCheck(c Check) error {
	n := 0
	for _, v := range []string{c.HTTP, c.TCP, c.Docker, c.Kubernetes} {
		if v != "" {
			n++
		}
	}
	switch {
	case n != 1:
		return errors.New("check: set exactly one of http, tcp, docker or kubernetes")
	case c.Docker != "" && (len(c.Docker) > 255 || !containerNameRe.MatchString(c.Docker)):
		return errors.New("check.docker: must be a container name")
	case c.Kubernetes != "" && !kubeServiceRe.MatchString(c.Kubernetes):
		return errors.New("check.kubernetes: must be <namespace>/<service>")
	}
	return nil
}
