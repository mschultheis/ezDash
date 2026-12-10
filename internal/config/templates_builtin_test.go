package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

// builtinWant is the expected widget and value count of each built-in
// template when every param (required and optional) is set.
var builtinWant = map[string]struct {
	widget string
	values int
}{
	"netdata-host":        {"stat", 3},
	"zabbix-host":         {"stat", 3},
	"argocd":              {"list", 4},
	"grafana-alerts":      {"stat", 2},
	"home-assistant":      {"stat", 3},
	"unifi":               {"list", 4},
	"longhorn":            {"list", 4},
	"technitium":          {"stat", 3},
	"tailscale":           {"stat", 3},
	"nfsensei":            {"list", 4},
	"nfsensei-probes":     {"list", 4},
	"mikrotik-mktxp":      {"list", 4},
	"fritzbox-exporter":   {"list", 4},
	"proxmox":             {"list", 4},
	"traefik":             {"list", 4},
	"opnsense":            {"list", 4},
	"synology":            {"list", 4},
	"pihole":              {"list", 5},
	"adguard":             {"list", 4},
	"jellyfin":            {"list", 4},
	"plex":                {"list", 4},
	"uptime-kuma":         {"list", 4},
	"portainer":           {"list", 5},
	"nextcloud":           {"list", 5},
	"immich":              {"list", 3},
	"sonarr":              {"list", 4},
	"radarr":              {"list", 4},
	"paperless":           {"list", 4},
	"truenas":             {"list", 5},
	"mikrotik-routeros":   {"list", 5},
	"vaultwarden":         {"list", 2},
	"opendtu":             {"list", 5},
	"idrac":               {"list", 4},
	"influxdb-health":     {"list", 3},
	"zigbee2mqtt":         {"link", 0},
	"dozzle":              {"link", 0},
	"cockpit":             {"link", 0},
	"qbittorrent":         {"list", 4},
	"sabnzbd":             {"list", 4},
	"prowlarr":            {"list", 4},
	"seerr":               {"list", 4},
	"tautulli":            {"list", 4},
	"healthchecks":        {"list", 4},
	"gitea":               {"list", 2},
	"authentik":           {"list", 4},
	"speedtest-tracker":   {"list", 4},
	"host-glances":        {"stat", 3},
	"headscale":           {"list", 4},
	"komodo":              {"list", 4},
	"caddy":               {"list", 3},
	"cloudflared":         {"list", 4},
	"cloudflare-tunnels":  {"list", 4},
	"nginx-proxy-manager": {"list", 4},
	"homebridge":          {"list", 4},
	"ntfy":                {"list", 3},

	"kubernetes-cluster-prometheus": {"list", 5},
	"kubernetes-cluster-influx":     {"list", 5},
	"host-prometheus":               {"stat", 3},
	"host-influx":                   {"stat", 3},
	"docker-containers-prometheus":  {"list", 3},
	"docker-containers-influx":      {"list", 3},
	"interfaces-prometheus":         {"list", 4},
	"interfaces-zabbix":             {"list", 4},
	"interfaces-influx":             {"list", 4},
}

// TestBuiltinTemplatesValid loads every built-in template with all of its
// params set and checks widget and number of values against builtinWant.
func TestBuiltinTemplatesValid(t *testing.T) {
	entries, err := builtinTemplates.ReadDir("widgets")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, len(entries), len(builtinWant))
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".yaml")
		t.Run(name, func(t *testing.T) {
			want, ok := builtinWant[name]
			testutil.Require(t, ok, "no expectation for built-in template "+name)
			tpl, err := loadTemplate(t.TempDir(), name)
			testutil.Require(t, err == nil && tpl != nil, err)
			params := ""
			for _, p := range sortedKeys(tpl.Params) {
				switch {
				case tpl.Params[p].Secret:
					params += p + ": \"${EZDASH_SECRET_X}\", "
				case p == "url":
					params += p + ": \"http://example.invalid:1\", "
				default:
					params += p + ": value, "
				}
			}
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "sources.yaml"), "sources: {}\n")
			writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
				"          - template: "+name+"\n            params: { "+strings.TrimSuffix(params, ", ")+" }\n")
			c, err := LoadWith(dir, testResolver(t))
			testutil.Require(t, err == nil, err)
			tile := c.Pages[0].Groups[0].Tiles[0]
			testutil.Eq(t, tile.Widget, want.widget)
			testutil.Eq(t, len(tile.Values), want.values)
		})
	}
}
