package editor

import (
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// testDiscovery is a discovery snapshot with one placed tile, one skipped
// object, one tile overridden by dashboard.yaml and a kind-level issue.
func testDiscovery() Discovery {
	jelly := config.ObjectRef{Provider: config.ProviderKubernetes, Kind: "ingress", Namespace: "media", Name: "jellyfin"}
	bad := config.ObjectRef{Provider: config.ProviderDocker, Kind: "container", Name: "bad"}
	lnk := config.ObjectRef{Provider: config.ProviderDocker, Kind: "container", Name: "lnk"}
	routes := config.ObjectRef{Provider: config.ProviderKubernetes, Kind: "ingressroute"}
	return Discovery{
		Providers: []discovery.ProviderStatus{
			{Name: "docker", LastOK: time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC), Objects: 2, Tiles: 1, Skipped: 1,
				Issues: []config.DiscoveryIssue{{Ref: bad, Key: "ezdash.order", Error: "not an integer"}}},
			{Name: "kubernetes", Error: "HTTP 403", Hint: "apply deploy/kubernetes/discovery-rbac.yaml",
				Issues: []config.DiscoveryIssue{{Ref: routes, Error: "CRD not installed"}}},
		},
		Items: []config.DiscoveredTile{
			{Ref: jelly, ID: "k8s.ingress.media.jellyfin", Title: "Jellyfin", Icon: "jellyfin",
				Href: "https://jellyfin.home.example", Size: "2x1", Template: "jellyfin",
				Params:    map[string]string{"url": "https://jellyfin.home.example", "api_key": "${EZDASH_SECRET_JELLYFIN}"},
				HealthRef: "k8s:media/jellyfin", Description: "Movies"},
			{Ref: lnk, ID: "lnk", Title: "Dup", Href: "https://lnk.home.example"},
		},
		Status: []config.DiscoveredStatus{
			{Ref: jelly, ID: "k8s.ingress.media.jellyfin", State: config.DiscoveredStateTile, Stale: true},
			{Ref: lnk, ID: "lnk", State: config.DiscoveredStateOverridden},
		},
	}
}

func TestDiscoveryEndpoint(t *testing.T) {
	e := newAPIEnv(t)
	code, out := e.do("GET", "/api/editor/discovery", nil)
	testutil.Eq(t, code, 200)
	testutil.Eq(t, len(out["providers"].([]any)), 0)
	testutil.Eq(t, len(out["objects"].([]any)), 0)

	e.st.SetDiscovery(testDiscovery)
	code, out = e.do("GET", "/api/editor/discovery", nil)
	testutil.Eq(t, code, 200)
	ps := out["providers"].([]any)
	testutil.Eq(t, len(ps), 2)
	d := ps[0].(map[string]any)
	testutil.Eq(t, d["name"], "docker")
	testutil.Eq(t, d["lastOK"], "2026-12-10T08:00:00Z")
	testutil.Eq(t, d["tiles"], 1.0)
	testutil.Eq(t, d["skipped"], 1.0)
	is := d["issues"].([]any)[0].(map[string]any)
	testutil.Eq(t, is["object"], "container bad")
	testutil.Eq(t, is["key"], "ezdash.order")
	testutil.Eq(t, is["error"], "not an integer")
	k := ps[1].(map[string]any)
	testutil.Eq(t, k["error"], "HTTP 403")
	testutil.Eq(t, k["hint"], "apply deploy/kubernetes/discovery-rbac.yaml")
	_, hasLast := k["lastOK"]
	testutil.Eq(t, hasLast, false)
	kind := k["issues"].([]any)[0].(map[string]any)["ref"].(map[string]any)
	testutil.Eq(t, kind["kind"], "ingressroute")
	testutil.Eq(t, kind["name"], "")

	objs := out["objects"].([]any)
	testutil.Eq(t, len(objs), 2)
	o := objs[0].(map[string]any)
	testutil.Eq(t, o["object"], "ingress media/jellyfin")
	testutil.Eq(t, o["id"], "k8s.ingress.media.jellyfin")
	testutil.Eq(t, o["state"], "tile")
	testutil.Eq(t, o["stale"], true)
	tile := o["tile"].(map[string]any)
	testutil.Eq(t, tile["id"], "k8s.ingress.media.jellyfin")
	testutil.Eq(t, tile["template"], "jellyfin")
	testutil.Eq(t, tile["size"], "2x1")
	testutil.Eq(t, tile["discovered"], "ingress media/jellyfin")
	params := tile["params"].(map[string]any)
	testutil.Eq(t, params["api_key"], "${EZDASH_SECRET_JELLYFIN}") // a reference, never the value
	// The platform health becomes the pinned tile's check.
	testutil.Eq(t, tile["check"].(map[string]any)["kubernetes"], "media/jellyfin")
	_, hasDesc := tile["description"]
	testutil.Eq(t, hasDesc, false) // not a dashboard.yaml field

	// Only placed tiles can be pinned.
	_, pinnable := objs[1].(map[string]any)["tile"]
	testutil.Eq(t, pinnable, false)
}

func TestEditDiscoveredTileRefused(t *testing.T) {
	e := newAPIEnv(t)
	e.st.SetDiscovery(testDiscovery)
	v := e.version("dashboard.yaml")
	const msg = "tile is discovered; edit its annotation or pin it"

	code, out := e.do("PUT", "/api/editor/tiles/k8s.ingress.media.jellyfin",
		map[string]any{"tile": map[string]any{"id": "k8s.ingress.media.jellyfin", "title": "X", "widget": "link", "href": "http://x"}, "version": v})
	testutil.Eq(t, code, 409)
	testutil.Eq(t, out["error"], msg)

	code, out = e.do("DELETE", "/api/editor/tiles/k8s.ingress.media.jellyfin?version="+v, nil)
	testutil.Eq(t, code, 409)
	testutil.Eq(t, out["error"], msg)
	testutil.Eq(t, e.file("dashboard.yaml"), apiDashboard)

	// A dashboard.yaml tile whose id a discovered object also uses
	// (overridden) stays editable.
	code, _ = e.do("DELETE", "/api/editor/tiles/lnk?version="+v, nil)
	testutil.Eq(t, code, 200)
	testutil.Require(t, !strings.Contains(e.file("dashboard.yaml"), "id: lnk"), e.file("dashboard.yaml"))
}

func TestAppendTileNamed(t *testing.T) {
	tile := map[string]any{"id": "docker.z2m", "title": "Zigbee", "widget": "link", "href": "https://z2m.home.example"}
	// Existing group: spliced at its end, comments kept.
	out, err := AppendTileNamed([]byte(apiDashboard), "P", "G", tile)
	testutil.Require(t, err == nil, err)
	s := string(out)
	testutil.Require(t, strings.Contains(s, "# the link tile\n"), s)
	testutil.Require(t, strings.Index(s, "id: docker.z2m") > strings.Index(s, "id: other"), s)
	testutil.Eq(t, strings.Count(s, "- name: G"), 1)

	// Missing group on an existing page: appended with show_title.
	out, err = AppendTileNamed([]byte(apiDashboard), "P", "Discovered", tile)
	testutil.Require(t, err == nil, err)
	s = string(out)
	testutil.Require(t, strings.Contains(s, "name: Discovered"), s)
	testutil.Require(t, strings.Contains(s, "show_title: true"), s)
	testutil.Require(t, strings.Index(s, "name: Discovered") > strings.Index(s, "id: other"), s)
	testutil.Require(t, strings.Contains(s, "# Main dashboard – hand written"), s)

	// Missing page: appended at the end.
	out, err = AppendTileNamed([]byte(apiDashboard), "Lab", "Discovered", tile)
	testutil.Require(t, err == nil, err)
	s = string(out)
	testutil.Require(t, strings.Contains(s, "name: Lab"), s)
	testutil.Require(t, strings.Index(s, "name: Lab") > strings.Index(s, "name: P"), s)
}

func TestPinThroughCreateTile(t *testing.T) {
	e := newAPIEnv(t)
	v := e.version("dashboard.yaml")
	tile := map[string]any{"id": "docker.z2m", "title": "Zigbee", "widget": "link", "href": "https://z2m.home.example",
		"check": map[string]any{"docker": "z2m"}}
	code, _ := e.do("POST", "/api/editor/tiles", map[string]any{
		"at": map[string]any{"page": "P", "group": "Discovered"}, "tile": tile, "version": v})
	testutil.Eq(t, code, 201)
	f := e.file("dashboard.yaml")
	testutil.Require(t, strings.Contains(f, "id: docker.z2m"), f)
	testutil.Require(t, strings.Contains(f, "docker: z2m"), f)

	// pos and at together, or neither: 400.
	v = e.version("dashboard.yaml")
	code, _ = e.do("POST", "/api/editor/tiles", map[string]any{"tile": tile, "version": v})
	testutil.Eq(t, code, 400)
	code, _ = e.do("POST", "/api/editor/tiles", map[string]any{"tile": tile, "version": v,
		"pos": map[string]any{"page": 0, "group": 0, "index": 0}, "at": map[string]any{"page": "P", "group": "G"}})
	testutil.Eq(t, code, 400)
}
