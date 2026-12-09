package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

const svcTemplate = `ezdash_template: 1
params:
  url: { required: true }
  key: { secret: true }
sources:
  api: { type: http, url: "{{url}}", headers: { X-Api-Key: "{{key}}" } }
tile:
  title: Svc
  widget: stat
  values:
    - { label: Up, source: api, query: "/status $.up" }
`

// otherTemplate names its URL param "base", not "url".
const otherTemplate = `ezdash_template: 1
params:
  base: { required: true }
  url: { default: "" }
  key: { secret: true }
sources:
  api: { type: http, url: "{{base}}", token: "{{key}}" }
tile:
  title: Other
  widget: stat
  values:
    - { label: Up, source: api, query: "/status $.up" }
`

// globTemplate reads whatever source its param names.
const globTemplate = `ezdash_template: 1
params:
  src: { required: true }
tile:
  title: Glob
  widget: stat
  values: [ { label: up, source: "{{src}}", query: up } ]
`

const discoverySources = `sources:
  secure: { type: prometheus, url: "http://prom.home.example", headers: { Authorization: "${EZDASH_SECRET_PROM}" } }
`

const discoveryEzdash = `discovery:
  secrets:
    allow:
      - secret: EZDASH_SECRET_KEY
        hosts: [svc.home.example, api.home.example:8443]
        namespaces: [media]
      - secret: EZDASH_SECRET_ANY
        hosts: [svc.home.example]
`

const discoveryDashboard = `pages:
  - name: Home
    groups:
      - name: Apps
        tiles:
          - { id: a, title: A, widget: link, href: "https://a.home.example" }
          - { id: jf, title: Pinned, widget: link, href: "https://jf.home.example" }
  - name: Media
    groups:
      - name: Streaming
        tiles:
          - { id: b, title: B, widget: link, href: "https://b.home.example" }
`

func discoveryBase(t *testing.T) (string, *Config) {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ezdash.yaml"), discoveryEzdash)
	writeFile(t, filepath.Join(dir, "sources.yaml"), discoverySources)
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), discoveryDashboard)
	testutil.Require(t, os.Mkdir(filepath.Join(dir, "widgets"), 0o755) == nil)
	writeFile(t, filepath.Join(dir, "widgets", "svc.yaml"), svcTemplate)
	writeFile(t, filepath.Join(dir, "widgets", "other.yaml"), otherTemplate)
	writeFile(t, filepath.Join(dir, "widgets", "glob.yaml"), globTemplate)
	c, err := LoadWith(dir, testResolver(t))
	testutil.Require(t, err == nil, err)
	return dir, c
}

var (
	refMedia = ObjectRef{Provider: ProviderKubernetes, Kind: "ingress", Namespace: "media", Name: "svc"}
	refOther = ObjectRef{Provider: ProviderKubernetes, Kind: "ingress", Namespace: "other", Name: "svc"}
	refCtr   = ObjectRef{Provider: ProviderDocker, Kind: "container", Name: "svc"}
)

func link(ref ObjectRef, id, title string) DiscoveredTile {
	return DiscoveredTile{Ref: ref, ID: id, Title: title, Href: "https://" + id + ".home.example"}
}

func merge(t *testing.T, items ...DiscoveredTile) (*Config, *Config, []DiscoveredStatus) {
	t.Helper()
	dir, base := discoveryBase(t)
	c, st := MergeDiscovered(base, dir, testResolver(t), items)
	testutil.Eq(t, len(st), len(items))
	return base, c, st
}

func titles(g Group) []string {
	var out []string
	for _, tl := range g.Tiles {
		out = append(out, tl.Title)
	}
	return out
}

func findTile(c *Config, id string) *Tile {
	for pi := range c.Pages {
		for gi := range c.Pages[pi].Groups {
			for ti := range c.Pages[pi].Groups[gi].Tiles {
				if tl := &c.Pages[pi].Groups[gi].Tiles[ti]; tl.ID == id {
					return tl
				}
			}
		}
	}
	return nil
}

func TestDashboardWins(t *testing.T) {
	base, c, st := merge(t, link(refMedia, "jf", "Discovered JF"))
	testutil.Eq(t, st[0].State, "overridden")
	testutil.Eq(t, st[0].ID, "jf")
	testutil.Eq(t, findTile(c, "jf").Title, "Pinned")
	testutil.Require(t, findTile(c, "jf").Discovered == nil, "pinned tile marked discovered")
	testutil.Eq(t, len(c.Pages), len(base.Pages))
	testutil.Eq(t, len(c.Pages[0].Groups), 1)
}

func TestAppendToExistingGroup(t *testing.T) {
	d := link(refMedia, "svc", "Svc")
	d.Page, d.Group, d.Stale, d.Description = "Media", "Streaming", true, "Movies and shows"
	base, c, st := merge(t, d)
	testutil.Eq(t, st[0].State, "tile")
	testutil.Eq(t, st[0].Stale, true)
	testutil.Eq(t, titles(c.Pages[1].Groups[0]), []string{"B", "Svc"})
	got := c.Pages[1].Groups[0].Tiles[1]
	testutil.Eq(t, got.Widget, "link")
	testutil.Eq(t, *got.Discovered, refMedia)
	testutil.Eq(t, got.Stale, true)
	testutil.Eq(t, got.Description, "Movies and shows")
	// The base config is untouched.
	testutil.Eq(t, titles(base.Pages[1].Groups[0]), []string{"B"})
}

func TestNewGroupAndNewPage(t *testing.T) {
	a := link(refMedia, "one", "One")
	b := link(refCtr, "two", "Two")
	b.Page = "Lab"
	base, c, st := merge(t, a, b)
	testutil.Eq(t, st[0].State, "tile")
	testutil.Eq(t, st[1].State, "tile")
	testutil.Eq(t, len(c.Pages), 3)
	testutil.Eq(t, c.Pages[0].Groups[1].Name, "Discovered")
	testutil.Eq(t, titles(c.Pages[0].Groups[1]), []string{"One"})
	testutil.Eq(t, c.Pages[2].Name, "Lab")
	testutil.Eq(t, c.Pages[2].Groups[0].Name, "Discovered")
	testutil.Eq(t, titles(c.Pages[2].Groups[0]), []string{"Two"})
	testutil.Eq(t, len(base.Pages), 2)
	testutil.Eq(t, len(base.Pages[0].Groups), 1)
}

func TestOrderThenTitle(t *testing.T) {
	a := link(refMedia, "a1", "Alpha")
	a.Order = 1
	z := link(refMedia, "z1", "Zulu")
	b := link(refMedia, "b1", "Bravo")
	_, c, _ := merge(t, a, z, b)
	testutil.Eq(t, titles(c.Pages[0].Groups[1]), []string{"Bravo", "Zulu", "Alpha"})
}

func TestDuplicateDiscoveredIDs(t *testing.T) {
	x := link(refMedia, "dup", "X")
	y := link(refCtr, "dup", "Y")
	ok := link(refOther, "fine", "Fine")
	_, c, st := merge(t, x, y, ok)
	for i := range 2 {
		testutil.Eq(t, st[i].State, "skipped")
		testutil.Require(t, strings.Contains(st[i].Error, "ingress media/svc") && strings.Contains(st[i].Error, "container svc"), st[i].Error)
	}
	testutil.Eq(t, st[2].State, "tile")
	testutil.Require(t, findTile(c, "dup") == nil, "duplicate placed")
}

func TestInvalidItemSkipped(t *testing.T) {
	bad := DiscoveredTile{Ref: refMedia, ID: "bad", Title: "Bad", Template: "no-such-template"}
	badHref := DiscoveredTile{Ref: refMedia, ID: "js", Title: "JS", Href: "javascript:alert(1)"}
	good := link(refCtr, "good", "Good")
	_, c, st := merge(t, bad, badHref, good)
	testutil.Eq(t, st[0].State, "skipped")
	testutil.Require(t, strings.Contains(st[0].Error, "unknown template"), st[0].Error)
	testutil.Eq(t, st[1].State, "skipped")
	testutil.Eq(t, st[2].State, "tile")
	testutil.Require(t, findTile(c, "good") != nil)
	testutil.Require(t, findTile(c, "bad") == nil && findTile(c, "js") == nil)
}

func svcTile(ref ObjectRef, url, key string) DiscoveredTile {
	return DiscoveredTile{Ref: ref, ID: "svc", Title: "Svc", Template: "svc",
		Params: map[string]string{"url": url, "key": key}}
}

// sourcesWith returns the names of sources whose config mentions s.
func sourcesWith(c *Config, s string) []string {
	var out []string
	for n, sc := range c.Sources {
		if strings.Contains(sc.URL+sc.Token+strings.Join(mapValues(sc.Headers), " "), s) {
			out = append(out, n)
		}
	}
	return out
}

func mapValues(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func TestDiscoveredSecretAllowed(t *testing.T) {
	for _, tc := range []struct {
		ref      ObjectRef
		url, key string
	}{
		{refMedia, "http://SVC.Home.Example:8080", "${EZDASH_SECRET_KEY}"}, // no port in entry: any port
		{refMedia, "https://api.home.example:8443/", "${EZDASH_SECRET_KEY}"},
		{refOther, "http://svc.home.example", "${EZDASH_SECRET_ANY}"}, // entry without namespaces
		{refCtr, "http://svc.home.example", "${EZDASH_SECRET_ANY}"},
		{refCtr, "http://evil.example", ""}, // no secret: no restriction
	} {
		base, c, st := merge(t, svcTile(tc.ref, tc.url, tc.key))
		testutil.Require(t, st[0].State == "tile", tc.url, ": ", st[0].Error)
		testutil.Eq(t, *findTile(c, "svc").Discovered, tc.ref)
		if tc.key != "" {
			testutil.Eq(t, len(sourcesWith(c, tc.key)), 1)
		}
		testutil.Eq(t, len(base.Sources), 1)
	}
}

func TestDiscoveredSecretHostNotAllowed(t *testing.T) {
	for _, tc := range []struct{ url, key string }{
		{"http://evil.example", "${EZDASH_SECRET_KEY}"},
		{"http://svc.home.example.evil.example", "${EZDASH_SECRET_KEY}"},
		{"https://api.home.example", "${EZDASH_SECRET_KEY}"},      // entry requires :8443
		{"https://api.home.example:9443", "${EZDASH_SECRET_KEY}"}, // wrong port
		{"http://svc.home.example", "${EZDASH_SECRET_OTHER}"},     // not in allow at all
	} {
		_, c, st := merge(t, svcTile(refMedia, tc.url, tc.key))
		testutil.Require(t, st[0].State == "skipped", tc.url, " ", tc.key, " not skipped")
		testutil.Require(t, findTile(c, "svc") == nil)
		testutil.Eq(t, len(sourcesWith(c, "${EZDASH_SECRET_KEY}")), 0)
	}
	// The host check follows the source URL, whatever the template calls
	// its URL param.
	d := DiscoveredTile{Ref: refMedia, ID: "o", Title: "O", Template: "other",
		Params: map[string]string{"url": "http://svc.home.example", "base": "http://evil.example", "key": "${EZDASH_SECRET_KEY}"}}
	_, c, st := merge(t, d)
	testutil.Require(t, st[0].State == "skipped", "evil base accepted")
	testutil.Require(t, strings.Contains(st[0].Error, "evil.example"), st[0].Error)
	testutil.Eq(t, len(sourcesWith(c, "${EZDASH_SECRET_KEY}")), 0)
	d.Params["base"] = "http://svc.home.example"
	_, _, st = merge(t, d)
	testutil.Require(t, st[0].State == "tile", st[0].Error)
}

func TestDiscoveredGlobalSourceRejected(t *testing.T) {
	d := DiscoveredTile{Ref: refMedia, ID: "g", Title: "G", Template: "glob", Params: map[string]string{"src": "secure"}}
	_, c, st := merge(t, d)
	testutil.Eq(t, st[0].State, "skipped")
	testutil.Require(t, strings.Contains(st[0].Error, "own sources") && strings.Contains(st[0].Error, `"secure"`), st[0].Error)
	testutil.Require(t, findTile(c, "g") == nil)

	// Nor the implicit source of another tile.
	a := svcTile(refMedia, "http://svc.home.example", "${EZDASH_SECRET_KEY}")
	dir, base := discoveryBase(t)
	c, st = MergeDiscovered(base, dir, testResolver(t), []DiscoveredTile{a})
	testutil.Eq(t, st[0].State, "tile")
	implicit := sourcesWith(c, "${EZDASH_SECRET_KEY}")[0]
	d.Params["src"] = implicit
	_, st = MergeDiscovered(c, dir, testResolver(t), []DiscoveredTile{d})
	testutil.Eq(t, st[0].State, "skipped")
}

func TestDiscoveredSourceCollision(t *testing.T) {
	dir, base := discoveryBase(t)
	d := svcTile(refCtr, "http://svc.home.example", "${EZDASH_SECRET_ANY}")
	c, st := MergeDiscovered(base, dir, testResolver(t), []DiscoveredTile{d})
	testutil.Eq(t, st[0].State, "tile")
	name := sourcesWith(c, "${EZDASH_SECRET_ANY}")[0]

	// An existing source under the same name but with other content (a
	// crafted hash collision) must not be replaced.
	seeded := SourceConfig{Name: name, Type: "http", URL: "http://dash.home.example", Token: "${EZDASH_SECRET_DASH}"}
	base.Sources[name] = seeded
	c, st = MergeDiscovered(base, dir, testResolver(t), []DiscoveredTile{d})
	testutil.Eq(t, st[0].State, "skipped")
	testutil.Require(t, strings.Contains(st[0].Error, "collides"), st[0].Error)
	testutil.Eq(t, c.Sources[name], seeded)

	// An identical source (same template and params) is shared.
	base.Sources[name] = c2Source(t, dir, d)
	_, st = MergeDiscovered(base, dir, testResolver(t), []DiscoveredTile{d})
	testutil.Eq(t, st[0].State, "tile")
}

// c2Source returns the implicit source d produces on its own.
func c2Source(t *testing.T, dir string, d DiscoveredTile) SourceConfig {
	t.Helper()
	_, base := discoveryBase(t)
	c, _ := MergeDiscovered(base, dir, testResolver(t), []DiscoveredTile{d})
	return c.Sources[sourcesWith(c, "${EZDASH_SECRET_ANY}")[0]]
}

func TestDiscoveredSecretNamespaceNotAllowed(t *testing.T) {
	for _, ref := range []ObjectRef{refOther, refCtr} {
		_, c, st := merge(t, svcTile(ref, "http://svc.home.example", "${EZDASH_SECRET_KEY}"))
		testutil.Require(t, st[0].State == "skipped", ref.String(), " not skipped")
		testutil.Eq(t, len(sourcesWith(c, "${EZDASH_SECRET_KEY}")), 0)
	}
}

func TestDiscoveredFileRefRejected(t *testing.T) {
	_, c, st := merge(t, svcTile(refMedia, "http://svc.home.example", "${file:key}"))
	testutil.Eq(t, st[0].State, "skipped")
	testutil.Require(t, strings.Contains(st[0].Error, "file"), st[0].Error)
	testutil.Eq(t, len(sourcesWith(c, "${file:")), 0)
}

func TestDiscoveredPlainSecretRejected(t *testing.T) {
	_, c, st := merge(t, svcTile(refMedia, "http://svc.home.example", "hunter2-plain"))
	testutil.Eq(t, st[0].State, "skipped")
	testutil.Require(t, !strings.Contains(st[0].Error, "hunter2"), st[0].Error)
	testutil.Eq(t, len(sourcesWith(c, "hunter2")), 0)
}

func TestDiscoveredSecretInNonParamField(t *testing.T) {
	d := link(refMedia, "x", "${EZDASH_SECRET_KEY}")
	_, _, st := merge(t, d)
	testutil.Eq(t, st[0].State, "skipped")
}

func TestDiscoveredNamespaceLimit(t *testing.T) {
	dir, base := discoveryBase(t)
	base.Settings.Discovery.Kubernetes.Namespaces = []string{"media"}
	_, st := MergeDiscovered(base, dir, testResolver(t), []DiscoveredTile{link(refOther, "o", "O"), link(refMedia, "m", "M")})
	testutil.Eq(t, st[0].State, "skipped")
	testutil.Eq(t, st[1].State, "tile")
}

func TestAllowHostValidation(t *testing.T) {
	for _, h := range []string{"svc.home.example", "svc", "SVC.Home.Example:8443", "192.0.2.1", "192.0.2.1:80",
		"2001:db8::1", "[2001:db8::1]", "[2001:db8::1]:8443", "jellyfin.media.svc"} {
		testutil.Require(t, checkAllowHost(h) == nil, h, ": ", checkAllowHost(h))
	}
	for _, h := range []string{"", "*.home.example", "*", "bücher.home.example", "svc.home.example.", "svc:", "svc:0",
		"svc:99999", "svc:+80", "a:b:c", "[192.0.2.1]", "[svc]", "http://svc", "svc/x", "user@svc", "-svc", "svc_1"} {
		testutil.Require(t, checkAllowHost(h) != nil, h, " accepted")
	}
}

func TestDiscoverySettings(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ezdash.yaml"), "title: x\n")
	s, err := LoadSettings(dir, testResolver(t))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s.Discovery, Discovery{Interval: time.Minute, StaleAfter: 10 * time.Minute,
		Kubernetes: KubeDiscovery{Kinds: []string{"ingress", "ingressroute", "service"}, HealthInterval: 30 * time.Second},
		Docker:     DockerDiscovery{Endpoint: "unix:///var/run/docker.sock", HealthInterval: 15 * time.Second}})

	writeFile(t, filepath.Join(dir, "ezdash.yaml"), `discovery:
  interval: 2m
  stale_after: 1h
  kubernetes: { enabled: true, namespaces: [media], kinds: [ingress], health_interval: 1m }
  docker: { enabled: true, endpoint: "tcp://socket-proxy:2375", health_interval: 5s }
  secrets:
    allow:
      - { secret: EZDASH_SECRET_KEY, hosts: [svc.home.example], namespaces: [media] }
  homepage_compat: true
`)
	s, err = LoadSettings(dir, testResolver(t))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, s.Discovery, Discovery{Interval: 2 * time.Minute, StaleAfter: time.Hour,
		Kubernetes:     KubeDiscovery{Enabled: true, Namespaces: []string{"media"}, Kinds: []string{"ingress"}, HealthInterval: time.Minute},
		Docker:         DockerDiscovery{Enabled: true, Endpoint: "tcp://socket-proxy:2375", HealthInterval: 5 * time.Second},
		Allow:          []SecretAllow{{Secret: "EZDASH_SECRET_KEY", Hosts: []string{"svc.home.example"}, Namespaces: []string{"media"}}},
		HomepageCompat: true})

	for _, bad := range []string{
		"discovery: { interval: soon }",
		"discovery: { kubernetes: { kinds: [pod] } }",
		"discovery: { docker: { endpoint: \"http://x\" } }",
		"discovery: { secrets: { allow: [ { secret: KEY, hosts: [a] } ] } }",
		"discovery: { secrets: { allow: [ { secret: EZDASH_SECRET_KEY } ] } }",
		"discovery: { secrets: { allow: [ { secret: EZDASH_SECRET_KEY, hosts: [\"http://a\"] } ] } }",
		"discovery: { unknown: 1 }",
		"discovery: { kubernetes: { namespaces: [Media] } }",
		"discovery: { kubernetes: { namespaces: [a.b] } }",
		"discovery: { secrets: { allow: [ { secret: EZDASH_SECRET_KEY, hosts: [a], namespaces: [\"x y\"] } ] } }",
		"discovery: { secrets: { allow: [ { secret: EZDASH_SECRET_KEY, hosts: [a], namespaces: [\"*\"] } ] } }",
	} {
		writeFile(t, filepath.Join(dir, "ezdash.yaml"), bad+"\n")
		_, err := LoadSettings(dir, testResolver(t))
		testutil.Require(t, err != nil, bad, " accepted")
	}
}
