// Package discovery turns Docker labels and Kubernetes annotations into
// discovered tiles (spec §6).
package discovery

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"github.com/mschultheis/ezdash/internal/config"
)

// Label prefixes: Docker labels use ezdash.<key>, Kubernetes annotations
// ezdash.io/<key>.
const (
	DockerPrefix = "ezdash."
	KubePrefix   = "ezdash.io/"
)

// paramKey is the key prefix (after the label prefix) of template params.
const paramKey = "param."

// paramForbidden are characters a param value from a label may not hold:
// templates put params into query strings and JSON paths, and whoever can
// label a container is less trusted than the dashboard.yaml author.
const paramForbidden = "'\"\\`\n\r"

// FromLabels reads the discovery labels of one object. ok is false if the
// object is not enabled for ezDash (and, with homepageCompat, carries no
// Homepage labels either). defaultHref is the object's own link (e.g. the
// first Ingress host), used when no href label is set. Errors name the
// offending label key; values are not validated beyond their syntax
// (config.MergeDiscovered does that).
func FromLabels(prefix string, labels map[string]string, ref config.ObjectRef, defaultHref string, homepageCompat bool) (config.DiscoveredTile, bool, error) {
	d := config.DiscoveredTile{Ref: ref, ID: DefaultID(ref), Title: ref.Name, Href: defaultHref}
	if labels[prefix+"enable"] != "true" {
		if homepageCompat {
			return fromHomepage(labels, d)
		}
		return d, false, nil
	}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var check string
	for _, k := range keys {
		v, name := labels[k], strings.TrimPrefix(k, prefix)
		switch name {
		case "enable":
		case "id":
			d.ID = v
		case "page":
			d.Page = v
		case "group":
			d.Group = v
		case "order":
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return d, false, fmt.Errorf("%s: must be an integer", k)
			}
			d.Order = n
		case "title":
			d.Title = v
		case "icon":
			d.Icon = v
		case "description":
			d.Description = v
		case "href":
			d.Href = v
		case "size":
			d.Size = v
		case "check":
			check = v
		case "template":
			d.Template = v
		default:
			p, ok := strings.CutPrefix(name, paramKey)
			if !ok {
				return d, false, fmt.Errorf("%s: unknown key", k)
			}
			if p == "" {
				return d, false, fmt.Errorf("%s: missing param name", k)
			}
			if strings.ContainsAny(v, paramForbidden) {
				return d, false, fmt.Errorf("%s: must not contain quotes, backslashes, backticks or line breaks", k)
			}
			if d.Params == nil {
				d.Params = map[string]string{}
			}
			d.Params[p] = v
		}
	}
	c, err := parseCheck(check, d.Href)
	if err != nil {
		return d, false, fmt.Errorf("%scheck: %w", prefix, err)
	}
	d.Check, d.NoCheck = c, check == "none"
	return d, true, nil
}

// LabelIssue turns a FromLabels error into an issue. An error of the form
// "<key>: <text>" puts the key into Key and only the text into Error, so
// logs and the editor do not repeat the key.
func LabelIssue(ref config.ObjectRef, err error) config.DiscoveryIssue {
	msg := err.Error()
	key, rest, found := strings.Cut(msg, ": ")
	if !found || len(key) > 64 || strings.ContainsAny(key, " \t") {
		return config.DiscoveryIssue{Ref: ref, Error: msg} // not a label key
	}
	return config.DiscoveryIssue{Ref: ref, Key: key, Error: rest}
}

// DefaultID is the tile id of an object without an id label:
// k8s.<kind>.<namespace>.<name> or docker.<container name>.
func DefaultID(ref config.ObjectRef) string {
	if ref.Provider == config.ProviderDocker {
		return "docker." + ref.Name
	}
	return "k8s." + ref.Kind + "." + ref.Namespace + "." + ref.Name
}

// parseCheck turns a check label into a Check: "" and "none" give none
// (FromLabels records "none" as NoCheck, which also switches platform
// health off),
// "http" checks href, http(s)://... an explicit URL, tcp://host:port a TCP
// connect.
func parseCheck(v, href string) (*config.Check, error) {
	switch {
	case v == "" || v == "none":
		return nil, nil
	case v == "http":
		if href == "" {
			return nil, fmt.Errorf("http needs an href")
		}
		return &config.Check{HTTP: href}, nil
	case hasPrefixFold(v, "http://") || hasPrefixFold(v, "https://"):
		return &config.Check{HTTP: v}, nil
	case hasPrefixFold(v, "tcp://"):
		addr := v[len("tcp://"):]
		host, port, err := net.SplitHostPort(addr)
		if err != nil || host == "" || port == "" {
			return nil, fmt.Errorf("tcp check must be tcp://host:port")
		}
		return &config.Check{TCP: addr}, nil
	}
	return nil, fmt.Errorf("must be http, none, http(s)://... or tcp://host:port")
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// Homepage (gethomepage.dev) label sets read with discovery.homepage_compat.
const (
	homepageKube   = "gethomepage.dev/"
	homepageDocker = "homepage."
)

// fromHomepage reads the Homepage labels of an object: on Kubernetes
// gethomepage.dev/enabled must be "true", on Docker homepage.group must be
// set. Only name, group, href, icon and description are used; widget.* and
// every other key are ignored, so Homepage widget secrets never reach a
// tile.
func fromHomepage(labels map[string]string, d config.DiscoveredTile) (config.DiscoveredTile, bool, error) {
	prefix := homepageDocker
	if d.Ref.Provider == config.ProviderKubernetes {
		prefix = homepageKube
		if labels[prefix+"enabled"] != "true" {
			return d, false, nil
		}
	} else if labels[prefix+"group"] == "" {
		return d, false, nil
	}
	for _, f := range []struct {
		key string
		dst *string
	}{
		{"name", &d.Title}, {"group", &d.Group}, {"href", &d.Href}, {"icon", &d.Icon}, {"description", &d.Description},
	} {
		if v := labels[prefix+f.key]; v != "" {
			*f.dst = v
		}
	}
	return d, true, nil
}
