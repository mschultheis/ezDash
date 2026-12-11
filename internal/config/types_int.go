package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/jsonpath"
	"github.com/mschultheis/ezdash/internal/secrets"
)

// Default icon settings (see Settings.Icons).
const (
	defaultIconStyle  = "mono"
	defaultIconRemote = "https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons"
)

// IconSettings is the icons section of ezdash.yaml.
type IconSettings struct {
	// Remote allows the server to fetch icons that are not bundled or
	// provided by the user.
	Remote bool
	// RemoteBase is the absolute https base URL of the dashboard-icons
	// layout (<base>/svg/<name>.svg, <base>/png/<name>.png).
	RemoteBase string
}

type rawIcons struct {
	Remote     *bool  `yaml:"remote"`
	RemoteBase string `yaml:"remote_base"`
}

// buildIcons validates icon_style and icons and fills the Settings fields.
func buildIcons(style string, r rawIcons, s *Settings) error {
	switch style {
	case "":
		style = defaultIconStyle
	case "mono", "brand":
	default:
		return fmt.Errorf("ezdash.yaml: icon_style: must be mono or brand")
	}
	s.IconStyle = style
	s.Icons = IconSettings{Remote: r.Remote == nil || *r.Remote, RemoteBase: defaultIconRemote}
	if r.RemoteBase != "" {
		u, err := url.Parse(r.RemoteBase)
		if err != nil || u.Host == "" || !strings.EqualFold(u.Scheme, "https") {
			return fmt.Errorf("ezdash.yaml: icons.remote_base: must be an absolute https URL")
		}
		s.Icons.RemoteBase = strings.TrimRight(r.RemoteBase, "/")
	}
	return nil
}

// BasicAuth is HTTP basic authentication for an http or influxdb source. Both fields are
// unexpanded: they may be literals or ${EZDASH_SECRET_<NAME>} references.
type BasicAuth struct {
	User     string `yaml:"user"`
	Password string `yaml:"password"`
}

// checkBasicAuth validates the basic_auth block of a source of type typ with
// the given (unexpanded) headers.
func checkBasicAuth(typ string, ba *BasicAuth, headers map[string]string, r secrets.Resolver) error {
	if ba == nil {
		return nil
	}
	if typ != "http" && typ != "influxdb" {
		return fmt.Errorf("basic_auth: not allowed for type %s", typ)
	}
	for h := range headers {
		if strings.EqualFold(h, "Authorization") {
			return errors.New("basic_auth: cannot be combined with an Authorization header")
		}
	}
	if ba.User == "" && ba.Password == "" {
		return errors.New("basic_auth: user or password required")
	}
	if err := r.Check(ba.User); err != nil {
		return fmt.Errorf("basic_auth.user: %w", err)
	}
	if err := r.Check(ba.Password); err != nil {
		return fmt.Errorf("basic_auth.password: %w", err)
	}
	return nil
}

// LoginOptions is the session login step of an http source: before the first
// query (and when the session is missing, older than TTL or rejected) ezDash
// sends a login request to Path on the source's own scheme and host and
// sends the session id from the answer with every query. Path, Body and
// Headers values are unexpanded; secret references may appear in them (in
// Path only in the query part).
type LoginOptions struct {
	Path    string
	Method  string // GET or POST
	Body    string
	Headers map[string]string
	// Session is the jsonpath of the session id in the login answer.
	Session string
	SendAs  LoginSendAs
	TTL     time.Duration // 0 = until rejected
	Logout  *LoginLogout
}

// LoginSendAs is where queries carry the session id: exactly one of a
// header or a query parameter. Prefix (header only) goes before the id in the
// header value, e.g. "Bearer ".
type LoginSendAs struct {
	Header string `yaml:"header"`
	Query  string `yaml:"query"`
	Prefix string `yaml:"prefix"`
}

// LoginLogout ends the session when the source is torn down.
type LoginLogout struct {
	Path   string `yaml:"path"`
	Method string `yaml:"method"` // GET, POST or DELETE
}

// rawLogin is the login block as written in sources.yaml or a template.
type rawLogin struct {
	Path    string            `yaml:"path"`
	Method  string            `yaml:"method"`
	Body    string            `yaml:"body"`
	Headers map[string]string `yaml:"headers"`
	Session string            `yaml:"session"`
	SendAs  LoginSendAs       `yaml:"send_as"`
	TTL     string            `yaml:"ttl"`
	Logout  *LoginLogout      `yaml:"logout"`
}

// buildLogin validates the login block of a source of type typ and returns
// it with defaults applied (nil if l is nil).
func buildLogin(typ string, l *rawLogin, r secrets.Resolver) (*LoginOptions, error) {
	if l == nil {
		return nil, nil
	}
	if typ != "http" {
		return nil, fmt.Errorf("login: not allowed for type %s", typ)
	}
	if err := checkLoginPath("login.path", l.Path); err != nil {
		return nil, err
	}
	if seg, _, _ := strings.Cut(l.Path, "?"); strings.Contains(seg, "${") {
		return nil, errors.New("login.path: secret references are allowed only in the query part")
	}
	out := &LoginOptions{Path: l.Path, Method: l.Method, Body: l.Body, Headers: l.Headers,
		Session: l.Session, SendAs: l.SendAs}
	if out.Method == "" {
		out.Method = "POST"
	}
	if out.Method != "GET" && out.Method != "POST" {
		return nil, errors.New("login.method: must be GET or POST")
	}
	for _, f := range []struct{ name, v string }{{"login.path", l.Path}, {"login.body", l.Body}} {
		if err := r.Check(f.v); err != nil {
			return nil, fmt.Errorf("%s: %w", f.name, err)
		}
	}
	for _, h := range sortedKeys(l.Headers) {
		if err := r.Check(l.Headers[h]); err != nil {
			return nil, fmt.Errorf("login.headers.%s: %w", h, err)
		}
	}
	if l.Session == "" {
		return nil, errors.New("login.session: required")
	}
	expr, err := jsonpath.Parse(l.Session)
	if err != nil {
		return nil, fmt.Errorf("login.session: %w", err)
	}
	if !expr.Single() {
		return nil, errors.New("login.session: must select a single value")
	}
	if (l.SendAs.Header == "") == (l.SendAs.Query == "") {
		return nil, errors.New("login.send_as: set exactly one of header or query")
	}
	if strings.Contains(l.SendAs.Header+l.SendAs.Query+l.SendAs.Prefix, "${") {
		return nil, errors.New("login.send_as: secret references are not allowed")
	}
	if l.SendAs.Prefix != "" && l.SendAs.Header == "" {
		return nil, errors.New("login.send_as.prefix: only allowed with header")
	}
	if strings.ContainsAny(l.SendAs.Prefix, "\r\n") {
		return nil, errors.New("login.send_as.prefix: must not contain line breaks")
	}
	if out.TTL, err = parseDur(l.TTL, 0); err != nil {
		return nil, fmt.Errorf("login.ttl: %w", err)
	}
	if l.Logout != nil {
		lo := *l.Logout
		if err := checkLoginPath("login.logout.path", lo.Path); err != nil {
			return nil, err
		}
		if strings.Contains(lo.Path, "${") {
			return nil, errors.New("login.logout.path: secret references are not allowed")
		}
		if lo.Method == "" {
			lo.Method = "POST"
		}
		if lo.Method != "GET" && lo.Method != "POST" && lo.Method != "DELETE" {
			return nil, errors.New("login.logout.method: must be GET, POST or DELETE")
		}
		out.Logout = &lo
	}
	return out, nil
}

// checkLoginPath requires a path (not a URL) starting with a single "/", so
// the request always goes to the source's own scheme and host.
func checkLoginPath(field, p string) error {
	switch {
	case p == "":
		return fmt.Errorf("%s: required", field)
	case !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//"):
		return fmt.Errorf("%s: must start with /", field)
	}
	return nil
}

// Discovery providers.
const (
	ProviderKubernetes = "kubernetes"
	ProviderDocker     = "docker"
)

// Discovery is the discovery section of ezdash.yaml.
type Discovery struct {
	Interval, StaleAfter time.Duration
	Kubernetes           KubeDiscovery
	Docker               DockerDiscovery
	// Allow (yaml secrets.allow) lists the secrets discovered tiles may use.
	Allow          []SecretAllow
	HomepageCompat bool
}

// KubeDiscovery configures the Kubernetes provider (in-cluster only).
type KubeDiscovery struct {
	Enabled bool
	// Namespaces limits discovery; empty means all the account may list.
	Namespaces, Kinds []string
	HealthInterval    time.Duration
}

// DockerDiscovery configures the Docker provider.
type DockerDiscovery struct {
	Enabled        bool
	Endpoint       string // unix:///path or tcp://host:port
	HealthInterval time.Duration
}

// SecretAllow lets discovered tiles use one secret, only towards Hosts
// (host or host:port) and, if Namespaces is set, only from Kubernetes
// objects in those namespaces.
type SecretAllow struct {
	Secret            string // EZDASH_SECRET_<NAME>
	Hosts, Namespaces []string
}

// ObjectRef names the platform object a discovered tile came from.
type ObjectRef struct {
	Provider, Kind, Namespace, Name string
}

// String is "<kind> <namespace>/<name>", or "<kind> <name>" without a
// namespace (e.g. "ingress media/jellyfin", "container jellyfin"). A
// kind-level ref (no name) reads "ingressroute (all)" or "ingress
// tools/(all)".
func (r ObjectRef) String() string {
	name := r.Name
	if name == "" {
		name = "(all)"
	}
	if r.Namespace == "" {
		return r.Kind + " " + name
	}
	return r.Kind + " " + r.Namespace + "/" + name
}

// DiscoveredTile is the flat tile record a discovery provider produces from
// labels or annotations. Values are unchecked; MergeDiscovered validates.
type DiscoveredTile struct {
	Ref                                                             ObjectRef
	ID, Page, Group, Title, Icon, Description, Href, Size, Template string
	Order                                                           int
	Check                                                           *Check
	Params                                                          map[string]string
	// HealthRef is the platform object the tile's health is read from
	// (filled by the providers): docker:<container> or
	// k8s:<namespace>/<service>. Without an explicit Check it becomes the
	// tile's check, ahead of a template's meta.check.
	HealthRef string
	// NoCheck is set by an explicit check=none label: no check at all, not
	// even platform health or meta.check.
	NoCheck bool
	Stale   bool
}

// DiscoveryIssue is an object a provider could not turn into a
// DiscoveredTile (e.g. a malformed label). Key is the offending label key.
type DiscoveryIssue struct {
	Ref        ObjectRef
	Key, Error string
}

// Discovered tile states in DiscoveredStatus.
const (
	DiscoveredStateTile       = "tile"       // placed on the dashboard
	DiscoveredStateSkipped    = "skipped"    // invalid, see Error
	DiscoveredStateOverridden = "overridden" // dashboard.yaml has a tile with that id
)

// DiscoveredStatus is the merge result of one DiscoveredTile.
type DiscoveredStatus struct {
	Ref              ObjectRef
	ID, State, Error string
	Stale            bool
}
