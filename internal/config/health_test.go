package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestCheckExactlyOneKind(t *testing.T) {
	ok := map[string]Check{
		", check: {http: \"https://x.test/health\"}":  {HTTP: "https://x.test/health"},
		", check: {tcp: \"x.test:22\"}":               {TCP: "x.test:22"},
		", check: {docker: zigbee2mqtt}":              {Docker: "zigbee2mqtt"},
		", check: {docker: my_app.1}":                 {Docker: "my_app.1"},
		", check: {kubernetes: home/zigbee2mqtt}":     {Kubernetes: "home/zigbee2mqtt"},
		", check: {kubernetes: kube-system/coredns}":  {Kubernetes: "kube-system/coredns"},
		", check: {kubernetes: \"media/jellyfin-1\"}": {Kubernetes: "media/jellyfin-1"},
	}
	for extra, want := range ok {
		c, err := loadDash(t, tileDash(extra))
		testutil.Require(t, err == nil, extra, err)
		testutil.Eq(t, *c.Pages[0].Groups[0].Tiles[0].Check, want)
	}
	bad := map[string]string{
		", check: {docker: a, kubernetes: b/c}":          "exactly one of http, tcp, docker or kubernetes",
		", check: {http: \"https://x.test\", docker: a}": "exactly one of http, tcp, docker or kubernetes",
		", check: {docker: \"/a\"}":                      "check.docker: must be a container name",
		", check: {docker: \"a b\"}":                     "check.docker: must be a container name",
		", check: {kubernetes: jellyfin}":                "check.kubernetes: must be <namespace>/<service>",
		", check: {kubernetes: \"Media/jellyfin\"}":      "check.kubernetes: must be <namespace>/<service>",
		", check: {kubernetes: \"media/a/b\"}":           "check.kubernetes: must be <namespace>/<service>",
		", check: {ping: x}":                             "ping",
	}
	for extra, want := range bad {
		_, err := loadDash(t, tileDash(extra))
		testutil.Require(t, err != nil && strings.Contains(err.Error(), want), extra, ": ", err)
	}
}

// TestLegacyDashboardChecks: dashboard.yaml keeps the check forms older
// releases accepted (http+tcp runs http, an empty check is no check), with
// a warning naming the tile; the editor's strict load rejects them.
func TestLegacyDashboardChecks(t *testing.T) {
	cases := map[string]*Check{
		", id: both, check: {http: \"https://x.test\", tcp: \"x:1\"}": {HTTP: "https://x.test"},
		", id: both, check: {}": nil,
	}
	for extra, want := range cases {
		c, err := loadDash(t, tileDash(extra))
		testutil.Require(t, err == nil, extra, err)
		testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].Check, want)
		testutil.Eq(t, len(c.Warnings), 1)
		testutil.Require(t, strings.Contains(c.Warnings[0], `id "both"`), c.Warnings[0])

		dir := newDir(t)
		writeFile(t, filepath.Join(dir, "dashboard.yaml"), tileDash(extra))
		_, err = LoadStrictWith(dir, testResolver(t))
		testutil.Require(t, err != nil && strings.Contains(err.Error(), "exactly one of http, tcp, docker or kubernetes"), extra, err)
	}
	c, err := loadDash(t, tileDash(", check: {tcp: \"x:1\"}"))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(c.Warnings), 0)
}

// metaCheckTemplate is a link template with a default HTTP check.
const metaCheckTemplate = `ezdash_template: 1
params:
  url: { required: true }
meta:
  check: { http: "{{url}}/health" }
tile:
  title: Z2M
  widget: link
  href: "{{url}}"
`

func platformBase(t *testing.T) (string, *Config) {
	t.Helper()
	dir, _ := discoveryBase(t)
	writeFile(t, filepath.Join(dir, "widgets", "z2m.yaml"), metaCheckTemplate)
	c, err := LoadWith(dir, testResolver(t))
	testutil.Require(t, err == nil, err)
	return dir, c
}

func mergeOne(t *testing.T, d DiscoveredTile) *Tile {
	t.Helper()
	dir, base := platformBase(t)
	c, st := MergeDiscovered(base, dir, testResolver(t), []DiscoveredTile{d})
	testutil.Eq(t, st[0].State, DiscoveredStateTile)
	tl := findTile(c, d.ID)
	testutil.Require(t, tl != nil, "tile missing")
	return tl
}

func TestDiscoveredTileDefaultsToPlatformCheck(t *testing.T) {
	d := link(refCtr, "z", "Z")
	d.HealthRef = "docker:zigbee2mqtt"
	testutil.Eq(t, mergeOne(t, d).Check, &Check{Docker: "zigbee2mqtt"})

	k := link(refMedia, "j", "J")
	k.HealthRef = "k8s:media/jellyfin"
	testutil.Eq(t, mergeOne(t, k).Check, &Check{Kubernetes: "media/jellyfin"})

	none := link(refCtr, "n", "N") // no HealthRef: no check
	testutil.Require(t, mergeOne(t, none).Check == nil)
}

func TestEzdashCheckOverridesPlatformCheck(t *testing.T) {
	d := link(refCtr, "z", "Z")
	d.HealthRef = "docker:zigbee2mqtt"
	d.Check = &Check{TCP: "192.0.2.5:8080"}
	testutil.Eq(t, mergeOne(t, d).Check, &Check{TCP: "192.0.2.5:8080"})

	// ezdash.check=none switches every check off, platform health too.
	off := link(refCtr, "o", "O")
	off.HealthRef = "docker:zigbee2mqtt"
	off.NoCheck = true
	testutil.Require(t, mergeOne(t, off).Check == nil)
}

func TestDiscoveredHealthBeatsMetaCheck(t *testing.T) {
	d := DiscoveredTile{Ref: refCtr, ID: "z2m", Template: "z2m", HealthRef: "docker:zigbee2mqtt",
		Params: map[string]string{"url": "http://192.0.2.7:8080"}}
	testutil.Eq(t, mergeOne(t, d).Check, &Check{Docker: "zigbee2mqtt"})

	// Without platform health the template's meta.check applies.
	d.HealthRef = ""
	testutil.Eq(t, mergeOne(t, d).Check, &Check{HTTP: "http://192.0.2.7:8080/health"})

	// An explicit label beats both.
	d.HealthRef, d.Check = "docker:zigbee2mqtt", &Check{HTTP: "http://192.0.2.7:8080/ping"}
	testutil.Eq(t, mergeOne(t, d).Check, &Check{HTTP: "http://192.0.2.7:8080/ping"})

	// none beats the template's meta.check too.
	d.Check, d.NoCheck = nil, true
	testutil.Require(t, mergeOne(t, d).Check == nil)
}

func TestDashboardMetaCheckDockerParam(t *testing.T) {
	dir := t.TempDir()
	testutil.Require(t, os.Mkdir(filepath.Join(dir, "widgets"), 0o755) == nil)
	writeFile(t, filepath.Join(dir, "sources.yaml"), "sources: {}\n")
	writeFile(t, filepath.Join(dir, "widgets", "t.yaml"), "ezdash_template: 1\nparams:\n  ctr: { required: true }\n"+
		"meta:\n  check: { docker: \"{{ctr}}\" }\ntile:\n  title: T\n  widget: link\n")
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages:\n  - name: P\n    groups:\n      - tiles:\n"+
		"          - { template: t, params: { ctr: z2m } }\n")
	c, err := LoadWith(dir, testResolver(t))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Pages[0].Groups[0].Tiles[0].Check, &Check{Docker: "z2m"})
}
