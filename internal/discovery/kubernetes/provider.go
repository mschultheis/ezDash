package kubernetes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
)

// object is the part of an Ingress, IngressRoute or Service the provider
// reads. Fields of other kinds stay zero.
type object struct {
	Metadata struct {
		Name        string            `json:"name"`
		Namespace   string            `json:"namespace"`
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
	Spec struct {
		// Ingress
		Rules []struct {
			Host string `json:"host"`
			HTTP struct {
				Paths []struct {
					Backend struct {
						Service struct {
							Name string `json:"name"`
						} `json:"service"`
					} `json:"backend"`
				} `json:"paths"`
			} `json:"http"`
		} `json:"rules"`
		TLS json.RawMessage `json:"tls"`
		// IngressRoute
		Routes []struct {
			Match    string `json:"match"`
			Services []struct {
				Name string `json:"name"`
			} `json:"services"`
		} `json:"routes"`
	} `json:"spec"`
}

// Provider is the Kubernetes discovery provider.
type Provider struct {
	c      *client
	cfg    config.KubeDiscovery
	compat bool
}

func newProvider(base string, token func() string, httpc *http.Client, cfg config.KubeDiscovery, compat bool) *Provider {
	return &Provider{c: &client{base: base, token: token, httpc: httpc}, cfg: cfg, compat: compat}
}

// Name implements discovery.Provider.
func (*Provider) Name() string { return config.ProviderKubernetes }

type kindSpec struct {
	kind   string
	group  string // API path prefix, e.g. /apis/networking.k8s.io/v1
	plural string
	tile   func(o object) (href, health string)
}

var kinds = []kindSpec{
	{"ingress", "/apis/networking.k8s.io/v1", "ingresses", ingressInfo},
	{"ingressroute", "/apis/traefik.io/v1alpha1", "ingressroutes", routeInfo},
	{"service", "/api/v1", "services", nil},
}

// List implements discovery.Provider. A failure that says nothing about a
// kind (transport error, HTTP 401, 429 or 5xx) fails the whole poll, so the
// manager keeps the last snapshot; a refused kind (HTTP 403, a missing CRD,
// another 4xx) is an issue and the other kinds are still listed.
func (p *Provider) List(ctx context.Context) ([]config.DiscoveredTile, []config.DiscoveryIssue, error) {
	var tiles []config.DiscoveredTile
	var issues []config.DiscoveryIssue
	for _, k := range kinds {
		if len(p.cfg.Kinds) > 0 && !slices.Contains(p.cfg.Kinds, k.kind) {
			continue
		}
		items, kindIssues, err := p.listKind(ctx, k)
		if err != nil {
			return nil, nil, err
		}
		issues = append(issues, kindIssues...)
		for _, o := range items {
			t, is, ok := p.tile(k, o)
			if is != nil {
				issues = append(issues, *is)
			}
			if ok {
				tiles = append(tiles, t)
			}
		}
	}
	return tiles, issues, nil
}

// listKind lists one kind in all namespaces or in the configured ones. A
// namespace that refuses the list becomes an issue for that namespace and
// the other namespaces are still listed.
func (p *Provider) listKind(ctx context.Context, k kindSpec) ([]object, []config.DiscoveryIssue, error) {
	namespaces := []string{""}
	if len(p.cfg.Namespaces) > 0 {
		namespaces = p.cfg.Namespaces
	}
	var all []object
	var issues []config.DiscoveryIssue
	for _, ns := range namespaces {
		path := k.group + "/" + k.plural
		scope := "kind " + k.kind
		if ns != "" {
			path = k.group + "/namespaces/" + url.PathEscape(ns) + "/" + k.plural
			scope += " in namespace " + ns
		}
		items, err := p.c.getList(ctx, path)
		var se *statusError
		if err != nil && !errors.As(err, &se) {
			return nil, nil, err
		}
		if se != nil {
			if fatal := pollError(se); fatal != nil {
				return nil, nil, fatal
			}
			if se.code == http.StatusNotFound && k.kind == "ingressroute" {
				// The CRD is cluster-wide: one issue, no other namespaces.
				return nil, []config.DiscoveryIssue{kindIssue(k.kind, "", "kind ingressroute: CRD not installed")}, nil
			}
			msg := scope + ": " + se.Error()
			if se.code == http.StatusForbidden {
				msg = scope + ": forbidden (apply deploy/kubernetes/discovery-rbac.yaml)"
			}
			issues = append(issues, kindIssue(k.kind, ns, msg))
			continue
		}
		all = append(all, items...)
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i].Metadata, all[j].Metadata
		if a.Namespace != b.Namespace {
			return a.Namespace < b.Namespace
		}
		return a.Name < b.Name
	})
	return all, issues, nil
}

func kindIssue(kind, ns, msg string) config.DiscoveryIssue {
	return config.DiscoveryIssue{Ref: config.ObjectRef{Provider: config.ProviderKubernetes, Kind: kind, Namespace: ns}, Error: msg}
}

// pollError turns API answers that say nothing about the listed kind into a
// poll failure: 401 (token rejected), 429 (throttled) and 5xx. It returns
// nil for the others.
func pollError(se *statusError) error {
	switch {
	case se.code == http.StatusUnauthorized:
		return &hintError{msg: "kubernetes discovery: " + se.Error() + " (token rejected)",
			hint: "the service account token was rejected; check automountServiceAccountToken and the ServiceAccount of the ezDash pod"}
	case se.code == http.StatusTooManyRequests || se.code >= 500:
		return fmt.Errorf("kubernetes discovery: API server answered %w", se)
	}
	return nil
}

func (p *Provider) tile(k kindSpec, o object) (config.DiscoveredTile, *config.DiscoveryIssue, bool) {
	m := o.Metadata
	ref := config.ObjectRef{Provider: config.ProviderKubernetes, Kind: k.kind, Namespace: m.Namespace, Name: m.Name}
	href, backend := "", m.Name
	if k.tile != nil {
		href, backend = k.tile(o)
	}
	t, ok, err := discovery.FromLabels(discovery.KubePrefix, m.Annotations, ref, href, p.compat)
	if err != nil {
		msg := err.Error()
		key, _, _ := strings.Cut(msg, ":")
		if len(key) > 64 || strings.ContainsAny(key, " \t") || key == msg {
			key = "" // not a label key: the error text says it all
		}
		return t, &config.DiscoveryIssue{Ref: ref, Key: key, Error: msg}, false
	}
	if !ok {
		return t, nil, false
	}
	if backend != "" {
		t.HealthRef = "k8s:" + m.Namespace + "/" + backend
	}
	return t, nil, true
}

// ingressInfo returns the default href (first rule host, https if a TLS
// entry covers it) and the backend Service of the first path.
func ingressInfo(o object) (string, string) {
	backend := ""
	if len(o.Spec.Rules) == 0 {
		return "", ""
	}
	r := o.Spec.Rules[0]
	if len(r.HTTP.Paths) > 0 {
		backend = r.HTTP.Paths[0].Backend.Service.Name
	}
	if r.Host == "" {
		return "", backend
	}
	scheme := "http"
	var tls []struct {
		Hosts []string `json:"hosts"`
	}
	_ = json.Unmarshal(o.Spec.TLS, &tls)
	for _, e := range tls {
		if len(e.Hosts) == 0 || slices.Contains(e.Hosts, r.Host) {
			scheme = "https"
		}
	}
	return scheme + "://" + r.Host, backend
}

var hostRe = regexp.MustCompile("Host\\(`([^`]+)`\\)")

// routeInfo returns the first Host(`x`) of the routes (https if spec.tls is
// set) and the first service of the first route.
func routeInfo(o object) (string, string) {
	backend := ""
	if len(o.Spec.Routes) > 0 && len(o.Spec.Routes[0].Services) > 0 {
		backend = o.Spec.Routes[0].Services[0].Name
	}
	for _, r := range o.Spec.Routes {
		if m := hostRe.FindStringSubmatch(r.Match); m != nil {
			scheme := "http"
			if len(o.Spec.TLS) > 0 && string(o.Spec.TLS) != "null" {
				scheme = "https"
			}
			return scheme + "://" + m[1], backend
		}
	}
	return "", backend
}
