package discovery

import (
	"errors"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/testutil"
)

var (
	ingRef = config.ObjectRef{Provider: config.ProviderKubernetes, Kind: "ingress", Namespace: "media", Name: "jellyfin"}
	ctrRef = config.ObjectRef{Provider: config.ProviderDocker, Kind: "container", Name: "jellyfin"}
)

func TestFromLabelsNotEnabled(t *testing.T) {
	for _, labels := range []map[string]string{
		nil,
		{"ezdash.io/title": "X"},
		{"ezdash.io/enable": "false"},
		{"ezdash.io/enable": "yes"},
	} {
		_, ok, err := FromLabels(KubePrefix, labels, ingRef, "", false)
		testutil.Require(t, err == nil, err)
		testutil.Require(t, !ok, "enabled for ", labels)
	}
}

func TestFromLabelsAllKeys(t *testing.T) {
	labels := map[string]string{
		"ezdash.io/enable":      "true",
		"ezdash.io/id":          "jf",
		"ezdash.io/page":        "Media",
		"ezdash.io/group":       "Streaming",
		"ezdash.io/order":       "-3",
		"ezdash.io/title":       "Jellyfin",
		"ezdash.io/icon":        "jellyfin",
		"ezdash.io/description": "Movies",
		"ezdash.io/href":        "https://jellyfin.home.example",
		"ezdash.io/size":        "s",
		"ezdash.io/check":       "none",
		"ezdash.io/template":    "jellyfin",
		"ezdash.io/param.url":   "http://jellyfin.media.svc:8096",
		"ezdash.io/param.key":   "${EZDASH_SECRET_JELLYFIN_KEY}",
		"other.io/x":            "ignored",
	}
	d, ok, err := FromLabels(KubePrefix, labels, ingRef, "https://default.home.example", false)
	testutil.Require(t, err == nil, err)
	testutil.Require(t, ok)
	testutil.Eq(t, d, config.DiscoveredTile{
		Ref: ingRef, ID: "jf", Page: "Media", Group: "Streaming", Order: -3,
		Title: "Jellyfin", Icon: "jellyfin", Description: "Movies",
		Href: "https://jellyfin.home.example", Size: "s", Template: "jellyfin",
		Params:  map[string]string{"url": "http://jellyfin.media.svc:8096", "key": "${EZDASH_SECRET_JELLYFIN_KEY}"},
		NoCheck: true,
	})
}

func TestFromLabelsDefaults(t *testing.T) {
	d, ok, err := FromLabels(KubePrefix, map[string]string{"ezdash.io/enable": "true"}, ingRef, "https://jellyfin.home.example", false)
	testutil.Require(t, err == nil && ok, err)
	testutil.Eq(t, d, config.DiscoveredTile{Ref: ingRef, ID: "k8s.ingress.media.jellyfin", Title: "jellyfin",
		Href: "https://jellyfin.home.example"})
}

func TestFromLabelsBadOrder(t *testing.T) {
	_, _, err := FromLabels(KubePrefix, map[string]string{"ezdash.io/enable": "true", "ezdash.io/order": "first"}, ingRef, "", false)
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "ezdash.io/order"), err)
}

func TestFromLabelsUnknownKey(t *testing.T) {
	_, _, err := FromLabels(DockerPrefix, map[string]string{"ezdash.enable": "true", "ezdash.titel": "x"}, ctrRef, "", false)
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "ezdash.titel"), err)
	_, _, err = FromLabels(DockerPrefix, map[string]string{"ezdash.enable": "true", "ezdash.param.": "x"}, ctrRef, "", false)
	testutil.Require(t, err != nil, "empty param name accepted")
}

// m1: param values from labels must not carry quotes, backslashes,
// backticks or newlines (they end up inside template strings and queries).
func TestFromLabelsParamCharacters(t *testing.T) {
	for _, v := range []string{"a'b", `a"b`, `a\b`, "a`b", "a\nb", "a\rb"} {
		_, _, err := FromLabels(DockerPrefix, map[string]string{"ezdash.enable": "true", "ezdash.param.host": v}, ctrRef, "", false)
		testutil.Require(t, err != nil && strings.Contains(err.Error(), "ezdash.param.host: must not contain quotes, backslashes, backticks or line breaks"), v, ": ", err)
	}
	d, ok, err := FromLabels(DockerPrefix, map[string]string{"ezdash.enable": "true", "ezdash.param.host": "nas-1.home.example:9100"}, ctrRef, "", false)
	testutil.Require(t, err == nil && ok, err)
	testutil.Eq(t, d.Params["host"], "nas-1.home.example:9100")
}

func TestFromLabelsCheck(t *testing.T) {
	cases := []struct {
		check, href string
		want        *config.Check
		bad         bool
	}{
		{"", "https://a.home.example", nil, false},
		{"none", "https://a.home.example", nil, false},
		{"http", "https://a.home.example", &config.Check{HTTP: "https://a.home.example"}, false},
		{"http", "", nil, true},
		{"http://192.0.2.5:8080/health", "", &config.Check{HTTP: "http://192.0.2.5:8080/health"}, false},
		{"https://a.home.example/ping", "", &config.Check{HTTP: "https://a.home.example/ping"}, false},
		{"tcp://192.0.2.5:5432", "", &config.Check{TCP: "192.0.2.5:5432"}, false},
		{"tcp://192.0.2.5", "", nil, true},
		{"tcp://", "", nil, true},
		{"ftp://a.home.example", "", nil, true},
		{"ping", "", nil, true},
	}
	for _, c := range cases {
		labels := map[string]string{"ezdash.enable": "true", "ezdash.href": c.href}
		if c.check != "" {
			labels["ezdash.check"] = c.check
		}
		d, ok, err := FromLabels(DockerPrefix, labels, ctrRef, "", false)
		if c.bad {
			testutil.Require(t, err != nil && strings.Contains(err.Error(), "ezdash.check"), c.check, ": ", err)
			continue
		}
		testutil.Require(t, err == nil && ok, c.check, ": ", err)
		testutil.Eq(t, d.Check, c.want)
		testutil.Eq(t, d.NoCheck, c.check == "none")
	}
}

func TestFromLabelsDefaultIDs(t *testing.T) {
	refs := map[config.ObjectRef]string{
		ingRef: "k8s.ingress.media.jellyfin",
		{Provider: config.ProviderKubernetes, Kind: "ingressroute", Namespace: "home", Name: "ha"}: "k8s.ingressroute.home.ha",
		{Provider: config.ProviderKubernetes, Kind: "service", Namespace: "db", Name: "pg"}:        "k8s.service.db.pg",
		ctrRef: "docker.jellyfin",
	}
	for ref, want := range refs {
		prefix := KubePrefix
		if ref.Provider == config.ProviderDocker {
			prefix = DockerPrefix
		}
		d, ok, err := FromLabels(prefix, map[string]string{prefix + "enable": "true"}, ref, "", false)
		testutil.Require(t, err == nil && ok, err)
		testutil.Eq(t, d.ID, want)
		testutil.Eq(t, d.Title, ref.Name)
	}
}

func TestObjectRefString(t *testing.T) {
	testutil.Eq(t, ingRef.String(), "ingress media/jellyfin")
	testutil.Eq(t, ctrRef.String(), "container jellyfin")
	// m8: kind-level refs (no object name)
	testutil.Eq(t, config.ObjectRef{Provider: config.ProviderKubernetes, Kind: "ingressroute"}.String(), "ingressroute (all)")
	testutil.Eq(t, config.ObjectRef{Provider: config.ProviderKubernetes, Kind: "ingress", Namespace: "tools"}.String(), "ingress tools/(all)")
}

// m8: the label key is reported once, in Key, not again in the error text.
func TestLabelIssue(t *testing.T) {
	_, _, err := FromLabels(KubePrefix, map[string]string{"ezdash.io/enable": "true", "ezdash.io/order": "x"}, ingRef, "", false)
	testutil.Eq(t, LabelIssue(ingRef, err), config.DiscoveryIssue{Ref: ingRef, Key: "ezdash.io/order", Error: "must be an integer"})
	_, _, err = FromLabels(DockerPrefix, map[string]string{"ezdash.enable": "true", "ezdash.check": "ftp://x"}, ctrRef, "", false)
	testutil.Eq(t, LabelIssue(ctrRef, err), config.DiscoveryIssue{Ref: ctrRef, Key: "ezdash.check",
		Error: "must be http, none, http(s)://... or tcp://host:port"})
	// not a key: the whole text stays
	testutil.Eq(t, LabelIssue(ctrRef, errors.New("something went wrong")),
		config.DiscoveryIssue{Ref: ctrRef, Error: "something went wrong"})
}

func TestHomepageCompatKubernetes(t *testing.T) {
	labels := map[string]string{
		"gethomepage.dev/enabled":      "true",
		"gethomepage.dev/name":         "Jellyfin",
		"gethomepage.dev/group":        "Media",
		"gethomepage.dev/href":         "https://jellyfin.home.example",
		"gethomepage.dev/icon":         "jellyfin.png",
		"gethomepage.dev/description":  "Movies",
		"gethomepage.dev/widget.type":  "jellyfin",
		"gethomepage.dev/widget.key":   "${EZDASH_SECRET_JELLYFIN_KEY}",
		"gethomepage.dev/pod-selector": "app=jellyfin",
	}
	_, ok, err := FromLabels(KubePrefix, labels, ingRef, "", false)
	testutil.Require(t, err == nil && !ok, "compat off but enabled")

	d, ok, err := FromLabels(KubePrefix, labels, ingRef, "https://default.home.example", true)
	testutil.Require(t, err == nil && ok, err)
	testutil.Eq(t, d, config.DiscoveredTile{Ref: ingRef, ID: "k8s.ingress.media.jellyfin", Group: "Media",
		Title: "Jellyfin", Icon: "jellyfin.png", Description: "Movies", Href: "https://jellyfin.home.example"})

	labels["gethomepage.dev/enabled"] = "false"
	_, ok, _ = FromLabels(KubePrefix, labels, ingRef, "", true)
	testutil.Require(t, !ok, "enabled=false read")
}

func TestHomepageCompatDocker(t *testing.T) {
	labels := map[string]string{
		"homepage.group":       "Media",
		"homepage.name":        "Jellyfin",
		"homepage.widget.type": "jellyfin",
		"homepage.widget.url":  "http://evil.example",
		"homepage.widget.key":  "${EZDASH_SECRET_JELLYFIN_KEY}",
	}
	d, ok, err := FromLabels(DockerPrefix, labels, ctrRef, "", true)
	testutil.Require(t, err == nil && ok, err)
	testutil.Eq(t, d, config.DiscoveredTile{Ref: ctrRef, ID: "docker.jellyfin", Group: "Media", Title: "Jellyfin"})

	delete(labels, "homepage.group")
	_, ok, _ = FromLabels(DockerPrefix, labels, ctrRef, "", true)
	testutil.Require(t, !ok, "docker compat needs homepage.group")
}

func TestEzdashLabelsWinOverHomepage(t *testing.T) {
	labels := map[string]string{"ezdash.enable": "true", "ezdash.title": "Mine", "homepage.group": "Media", "homepage.name": "Theirs"}
	d, ok, err := FromLabels(DockerPrefix, labels, ctrRef, "", true)
	testutil.Require(t, err == nil && ok, err)
	testutil.Eq(t, d.Title, "Mine")
	testutil.Eq(t, d.Group, "")
}
