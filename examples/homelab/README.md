# Homelab example (acceptance config)

A tile-for-tile rebuild of the [Homepage](https://gethomepage.dev) dashboard of
the talos homelab (`apps/platform/homepage/config/services.yaml` and
`widgets.yaml` in the talos repo). It is the acceptance config of milestone
M5: it must load, and with access to the cluster the Cluster tiles must show
live values with history.

This directory is **not** embedded into the binary and never used as a seed;
only [`examples/config`](../config) is.

## Run it

The URLs are in-cluster service names (`*.svc`), so the dashboard is meant to
run inside the cluster. Outside, port-forward VictoriaMetrics and point a copy
of `sources.yaml` (`vm.url`) at `http://127.0.0.1:<port>`; tiles of other
services then show errors.

```sh
# validate only (CI, no secrets needed)
go run ./cmd/ezdash check -allow-missing-secrets -config examples/homelab

# validate with the real secrets in the environment
go run ./cmd/ezdash check -config examples/homelab

# serve
EZDASH_CONFIG_DIR=examples/homelab go run ./cmd/ezdash
```

`ezdash check` loads the config with the same loader as the server and also
resolves every secret reference; it prints `ok: N pages, M tiles, K sources`
or the error and exits 1. `-allow-missing-secrets` treats unset
`EZDASH_SECRET_*` variables as set to a placeholder. Secret values are never
printed.

## Secrets

Set as environment variables (or swap the references for `${file:...}`):

| Variable | Used by | Permission |
| --- | --- | --- |
| `EZDASH_SECRET_HA_TOKEN` | `ha` source (Synology, weather), Home Assistant tile | long-lived token of a non-admin user |
| `EZDASH_SECRET_ARGOCD_TOKEN` | Argo CD tile | account with `applications, get` only |
| `EZDASH_SECRET_GRAFANA_TOKEN` | Grafana tile | service account token, Viewer role |
| `EZDASH_SECRET_UNIFI_KEY` | UniFi tile | UniFi API key |
| `EZDASH_SECRET_NFSENSEI_KEY` | nfSensei API tile | nfSensei API key (read scopes) |
| `EZDASH_SECRET_PVE_TOKEN` | Proxmox tile (group "More integrations") | API token secret, PVEAuditor role |
| `EZDASH_SECRET_JELLYFIN_KEY` | Jellyfin tile | Jellyfin API key |
| `EZDASH_SECRET_KUMA_KEY` | Uptime Kuma tile | Uptime Kuma API key |

Only referenced in commented-out tiles: `EZDASH_SECRET_TECHNITIUM_TOKEN`
(Dashboard: View), `EZDASH_SECRET_TAILSCALE_TOKEN` (`devices:core:read`).

Homepage's Grafana widget used a user name and password; the ezDash template
needs a service account token instead.

## Homepage → ezDash

| Homepage tile | ezDash tile (`id`) | Notes |
| --- | --- | --- |
| Cluster / CPU | `cluster-cpu` (stat) | same PromQL; sparkline, 6 h |
| Cluster / RAM | `cluster-ram` (stat) | same PromQL; `bbytes`; sparkline |
| Cluster / Workloads | `cluster-workloads` (list) | 4 metrics exceed a stat tile; sparkline |
| Cluster / Network & storage | `cluster-net-storage` (list) | 4 metrics; `B/s` for byterate; sparkline |
| — (new) | `wan` (timeseries) | **placeholder**: mikrotik-sw1 `ether24` (uplink to sw2) in bit/s; VM has no WAN counters, a real WAN graph needs nfSensei's Prometheus exporter scraped by VM |
| Network & NAS / nfSensei | `nfsensei-probes` (template `nfsensei-probes`) | same four probe queries |
| — (new) | `nfsensei-api` (template `nfsensei`) | REST API; **field names unverified**; nfSensei's own CA must be trusted |
| Network & NAS / Synology NAS | `synology` (list) | same four HA sensors via the `ha` source (template allows 3 entities); sparkline; check = siteMonitor |
| Network & NAS / mikrotik-sw1 | `mikrotik-sw1` (template `mikrotik-mktxp`) | same queries |
| Network & NAS / mikrotik-sw2 | `mikrotik-sw2` (template `mikrotik-mktxp`) | same queries |
| Network & NAS / Technitium | `technitium` (stat) | same probe queries; `technitium` template commented out (needs token) |
| Network & NAS / Tailscale | `tailscale` (stat) | pod stats from VM (`kube_pod_status_phase`, cAdvisor `container_*` metrics) instead of the k8s API; check against `https://login.tailscale.com`; `tailscale` template commented out (needs token) |
| Network & NAS / FRITZ!Box | `fritzbox` (link) | link only: the modem is not reachable from the cluster |
| Infrastructure / Argo CD | `argocd` (template `argocd`) | apps, synced, out of sync, degraded |
| Infrastructure / Longhorn | `longhorn` (template `longhorn`) | volumes, degraded, capacity, available |
| widgets.yaml / longhorn | `longhorn-storage` (stat) | used %, used, capacity from VM; sparkline |
| Infrastructure / Hubble, Headlamp, KubeVirt, Falco | `hubble`, `headlamp`, `kubevirt`, `falco` (status) | href + check = siteMonitor |
| Monitoring / Grafana | `grafana` (template `grafana-alerts`) | firing / pending alerts instead of Homepage's dashboards/alerts counts |
| Monitoring / VictoriaLogs, Perses, Zabbix, Wazuh | `victorialogs`, `perses`, `zabbix`, `wazuh` (status) | href + check = siteMonitor |
| Home automation / Home Assistant | `home-assistant` (template `home-assistant`) | NAS temperature and printer power |
| Home automation / Home Assistant "Weather" | `weather` (stat) | `weather.home` temperature attribute via the `ha` source (the template only reads `$.state`); sparkline, 24 h |
| Home automation / Zigbee2MQTT, Homebridge, FreePBX | `zigbee2mqtt`, `homebridge`, `freepbx` (status) | href + check = siteMonitor |
| Home automation / UniFi | `unifi` (template `unifi`) | WAN, LAN/WLAN users, devices; add `/proxy/network` to the url on a UniFi OS console |
| Other / Docs, Portfolio, Forgejo | `docs`, `portfolio`, `forgejo` (status) | href + check = siteMonitor |
| Other / Forgejo Runner | `forgejo-runner` (stat) | pod stats from VM like Tailscale; no HTTP endpoint, so no check |
| widgets.yaml / kubernetes (cluster) | `cluster-cpu`, `cluster-ram` | covered by the Cluster tiles |
| widgets.yaml / kubernetes (nodes) | — | gap: per-node widget is M5-UI |
| widgets.yaml / datetime | — | gap: header clock is M5-UI |
| widgets.yaml / search | — | gap: search bar is M5-UI |
| PWA look, Homepage icons (`*.svg`, `mdi-*`) | 1–2 character / emoji icons | gap: PWA manifest and named icon sets are M5-UI |

## Known differences and assumptions

- Thresholds (`warn`, `crit`) are new; Homepage had none. They compare
  strictly (`>`; `<` with `below: true`).
- The pod CPU/RAM queries for Tailscale and Forgejo Runner assume the VM
  stack scrapes cAdvisor (`container_cpu_usage_seconds_total`,
  `container_memory_working_set_bytes`); the Pods value only needs
  kube-state-metrics.
- `check.http` targets mirror Homepage's `siteMonitor`; some are in-cluster
  `http://*.svc` URLs, the rest go through the ingress.
- nfSensei's REST field names are guesses (its OpenAPI document needs a key);
  adjust the `*_query` params once the real responses are known.
