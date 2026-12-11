# Service integrations

Built-in [widget templates](../widget-templates.md) for common homelab services.
Each one needs a base `url` and a secret (`${EZDASH_SECRET_<NAME>}` or
`${file:<path>}`). Give the secret the least privilege the service offers.

All templates here use an `http` source, so the secret is only ever sent to
the host of the `url` you give (see
[Where secrets may go](../widget-templates.md#where-secrets-may-go)). Error texts
never contain the token, the host or the query string.

Missing your service? [Write your own integration](custom.md) or contribute it.

## Error classes and hints

Every source error of an `http` source is classified. The tile shows the short
message; the tile detail adds a hint. A template can replace the hint per class
in `meta.hints`; otherwise the default below is shown (translated). The state
API carries `error_class` and `hint`.

| Class | Example message | Default hint |
| --- | --- | --- |
| `unreachable` | `connection refused`, `dns lookup failed`, `timeout` | check the `url` param and that ezDash's network can reach it |
| `tls` | `certificate not trusted` | use the service's proper certificate, or a `sources.yaml` source with `insecure_tls` |
| `redirect` | `HTTP 302: redirected (not followed)` | the URL is probably incomplete or uses http instead of https |
| `auth` | `HTTP 401: token rejected` | check the secret; see the token setup |
| `forbidden` | `HTTP 403: token lacks permission` | the token lacks a permission |
| `login` | `login failed: HTTP 401` | check user and password; the login path may differ |
| `not_found` | `HTTP 404 on /api/v1/applications` | the service version may not have this endpoint |
| `format` | `answer is not JSON (looks like an HTML page)` | the URL points to a web UI or login page, not the API |
| `no_value` | `$.items[*] matched nothing` | the service may have changed its API, or the object does not exist |
| `server` | `HTTP 500` | the service itself reports an error; see its logs |

Paths in messages are the query path only. Logs get one `source error` line
(`tile`, `template`, `source`, `class`, `path`, `hint`) per change of a tile's
error and a `source recovered` line when it clears. The metric
`ezdash_source_errors_total{class}` counts each transition of a tile into an
error class once, not every poll.

## Available integrations

| Integration | Template | Shows |
| --- | --- | --- |
| [Argo CD](argocd.md) | `argocd` | Number of applications and how many are `Synced`, `OutOfSync` and `Degraded` (a `list` tile). |
| [Grafana alerts](grafana-alerts.md) | `grafana-alerts` | How many Grafana-managed alerts are firing and pending. |
| [Home Assistant](home-assistant.md) | `home-assistant` | State of up to three entities. |
| [UniFi Network](unifi.md) | `unifi` | WAN status, the number of wired (LAN) and wireless (WLAN) clients and the number of adopted devices (a `list` tile). |
| [Longhorn](longhorn.md) | `longhorn` | Volume counts and disk capacity (a `list` tile, no authentication). |
| [Technitium DNS](technitium.md) | `technitium` | Queries, blocked queries and clients of the last hour (a `stat` tile). |
| [Tailscale](tailscale.md) | `tailscale` | Number of devices, devices connected to the control server, and devices with an update available (a `stat` tile). |
| [nfSensei REST](nfsensei.md) | `nfsensei` | Version, CPU, RAM and first gateway status of an nfSensei firewall (a `list` tile). |
| [Ping and DNS probes](nfsensei-probes.md) | `nfsensei-probes` | Ping and DNS availability (1 h average) and latency, from blackbox exporter probes in a Prometheus-compatible store (a `list` tile). |
| [MikroTik via mktxp](mikrotik-mktxp.md) | `mikrotik-mktxp` | Ports up, received traffic, CPU load and temperature of a RouterOS device exported by [mktxp](https://github.com/akpw/mktxp) (a `list` tile). |
| [FRITZ!Box via fritz_exporter](fritzbox-exporter.md) | `fritzbox-exporter` | Uptime, WAN download/upload rate and DSL sync rate of a FRITZ!Box exported by [fritz_exporter](https://github.com/pdreker/fritz_exporter) (a `list` tile). |
| [Proxmox VE](proxmox.md) | `proxmox` | Nodes online, running VMs and containers, CPU load and RAM used of a Proxmox VE cluster (a `list` tile). |
| [Traefik](traefik.md) | `traefik` | HTTP routers and services with their error counts, from the Traefik API (a `list` tile). |
| [OPNsense](opnsense.md) | `opnsense` | Gateway status, firewall states, memory and WAN received bytes (a `list` tile). |
| [Synology DSM](synology.md) | `synology` | Volume status and usage, temperature and RAM of a DiskStation (a `list` tile). |
| [Pi-hole](pihole.md) | `pihole` | Blocking status, queries, blocked queries and share, and blocklist size of a Pi-hole v6 (a `list` tile). |
| [AdGuard Home](adguard.md) | `adguard` | Protection status, queries, blocked queries and average processing time (a `list` tile). |
| [Jellyfin](jellyfin.md) | `jellyfin` | Active streams and movie, series and episode counts (a `list` tile). |
| [Plex](plex.md) | `plex` | Active streams, libraries, item count of a library and server version (a `list` tile). |
| [Uptime Kuma](uptime-kuma.md) | `uptime-kuma` | Monitors up, down and pending from its Prometheus metrics (a `list` tile). |
| [Portainer](portainer.md) | `portainer` | Environments and total, running, stopped and paused containers of a Docker environment (a `list` tile). |
| [Nextcloud](nextcloud.md) | `nextcloud` | Users, files, shares, active users and version from the serverinfo app (a `list` tile). |
| [Immich](immich.md) | `immich` | Photos, videos and storage used from the server statistics, admin API key needed (a `list` tile). |
| [Sonarr](sonarr.md) | `sonarr` | Download queue, missing episodes, series and health issues (a `list` tile). |
| [Radarr](radarr.md) | `radarr` | Download queue, missing movies, movies and health issues (a `list` tile). |
| [Prowlarr](prowlarr.md) | `prowlarr` | Enabled indexers, indexers with a failure status, health issues and version (a `list` tile). |
| [qBittorrent](qbittorrent.md) | `qbittorrent` | Download and upload speed, downloading and active torrents (a `list` tile). |
| [SABnzbd](sabnzbd.md) | `sabnzbd` | Download speed, queue, data left and downloaded today (a `list` tile). |
| [Seerr (Jellyseerr, Overseerr)](seerr.md) | `seerr` | Pending and processing requests, open issues and version (a `list` tile). |
| [Tautulli](tautulli.md) | `tautulli` | Plex streams, direct plays, transcodes and the Plex connection (a `list` tile). |
| [Healthchecks](healthchecks.md) | `healthchecks` | Checks up, down and in grace, with a read-only API key (a `list` tile). |
| [Speedtest Tracker](speedtest-tracker.md) | `speedtest-tracker` | Download, upload, ping and health of the latest result (a `list` tile). |
| [Gitea / Forgejo](gitea.md) | `gitea` | Unread notifications and server version (a `list` tile). |
| [Forgejo](gitea.md) | `gitea` | Served by the Gitea template: same endpoints, same token scope. |
| [authentik](authentik.md) | `authentik` | Version, update available, connected workers and failed tasks (a `list` tile). |
| [Headscale](headscale.md) | `headscale` | Nodes, nodes online, users and version (a `list` tile). |
| [Komodo](komodo.md) | `komodo` | Healthy and unhealthy servers, running and unhealthy stacks (a `list` tile). |
| [Caddy](caddy.md) | `caddy` | Healthy and unhealthy reverse-proxy upstreams and the last config reload, from its metrics (a `list` tile). |
| [Cloudflare Tunnel (cloudflared)](cloudflared.md) | `cloudflared` | Edge connections, requests, request errors and version of one connector, from its metrics server (a `list` tile). |
| [Cloudflare Tunnels (API)](cloudflare-tunnels.md) | `cloudflare-tunnels` | Healthy, degraded and down tunnels of an account, from the Cloudflare API (a `list` tile). |
| [Nginx Proxy Manager](nginx-proxy-manager.md) | `nginx-proxy-manager` | Proxy hosts, offline hosts, version and update available (a `list` tile). |
| [Homebridge](homebridge.md) | `homebridge` | Status, CPU load, plugin updates and child bridges that are down (a `list` tile). |
| [ntfy](ntfy.md) | `ntfy` | Health, published messages and message rate, from the public endpoints (a `list` tile). |
| [Paperless-ngx](paperless.md) | `paperless` | Documents, inbox, tags and correspondents (a `list` tile). |
| [TrueNAS](truenas.md) | `truenas` | Version, uptime, pools, unhealthy pools and open alerts from the REST API v2.0 (a `list` tile; REST is deprecated since 25.04 and removed in 27). |
| [MikroTik RouterOS](mikrotik-routeros.md) | `mikrotik-routeros` | Version, CPU load, free RAM, uptime and running interfaces from the RouterOS v7 REST API (a `list` tile). |
| [Vaultwarden](vaultwarden.md) | `vaultwarden` | Version and liveness from the unauthenticated endpoints, no admin token (a `list` tile). |
| [OpenDTU](opendtu.md) | `opendtu` | Power, yield today and total and reachable inverters of Hoymiles inverters (a `list` tile). |
| [Dell iDRAC](idrac.md) | `idrac` | Power state, health, inlet temperature and power draw from Redfish (a `list` tile). |
| [InfluxDB health](influxdb-health.md) | `influxdb-health` | Status, version and message from `/health` of InfluxDB 2.x (a `list` tile). |
| [Zigbee2MQTT](zigbee2mqtt.md) | `zigbee2mqtt` | Link tile with a liveness check (no polling API). |
| [Dozzle](dozzle.md) | `dozzle` | Link tile with a liveness check (no polling API). |
| [Cockpit](cockpit.md) | `cockpit` | Link tile with a liveness check (no polling API). |
| [Kubernetes cluster (Prometheus)](kubernetes-cluster-prometheus.md) | `kubernetes-cluster-prometheus` | Nodes ready, running and failed pods, CPU and RAM from kube-state-metrics and node_exporter (a `list` tile). |
| [Kubernetes cluster (InfluxDB)](kubernetes-cluster-influx.md) | `kubernetes-cluster-influx` | Nodes ready, running pods, restarts, CPU and RAM from Telegraf in InfluxDB (a `list` tile). |
| [Host (Zabbix)](zabbix-host.md) | `zabbix-host` | CPU, RAM and load of a host monitored by Zabbix (a `stat` tile). |
| [Host (Glances)](host-glances.md) | `host-glances` | CPU, RAM and load of a Glances server, REST API 5 or 4 (a `stat` tile). |
| [Host (Netdata)](netdata-host.md) | `netdata-host` | CPU, RAM and load of a Netdata agent (a `stat` tile). |
| [Host (Prometheus)](host-prometheus.md) | `host-prometheus` | CPU, RAM and load of a host scraped by node_exporter (a `stat` tile). |
| [Host (InfluxDB)](host-influx.md) | `host-influx` | CPU, RAM and load of a host monitored by Telegraf (a `stat` tile). |
| [Docker containers (Prometheus)](docker-containers-prometheus.md) | `docker-containers-prometheus` | Running containers, CPU and RAM of a Docker host from cAdvisor (a `list` tile). |
| [Docker containers (InfluxDB)](docker-containers-influx.md) | `docker-containers-influx` | Running containers, CPU and RAM of a Docker host from Telegraf (a `list` tile). |
| [Network interface (Prometheus)](interfaces-prometheus.md) | `interfaces-prometheus` | Link, traffic and errors of one interface from snmp_exporter (a `list` tile). |
| [Network interface (Zabbix)](interfaces-zabbix.md) | `interfaces-zabbix` | Link, traffic and errors of one interface of a Zabbix agent host (a `list` tile). |
| [Network interface (InfluxDB)](interfaces-influx.md) | `interfaces-influx` | Traffic, errors and drops of one interface from Telegraf (a `list` tile). |

## Monitoring families

Some tiles exist for several monitoring backends. They share one `meta.family`
and differ in `meta.backend`; the editor shows one card per family with the
backends as choices. Inside a family the params keep their names: `url`,
`token` (secret), `host`, `title`, plus `job` (Prometheus, default `node`,
`cadvisor` or `snmp`) or `database` (InfluxDB, default `telegraf`) where the
backend needs it. Every variant has `sparkline: true`: the value queries also
run as range queries for the graph (Prometheus `query_range`, InfluxQL
`GROUP BY time($interval)`, Zabbix history).

| Family | Prometheus | InfluxDB (Telegraf) | Zabbix | Netdata | Glances |
| --- | --- | --- | --- | --- | --- |
| Host: CPU, RAM, load | [`host-prometheus`](host-prometheus.md) | [`host-influx`](host-influx.md) | [`zabbix-host`](zabbix-host.md) | [`netdata-host`](netdata-host.md) | [`host-glances`](host-glances.md) |
| Kubernetes cluster | [`kubernetes-cluster-prometheus`](kubernetes-cluster-prometheus.md) | [`kubernetes-cluster-influx`](kubernetes-cluster-influx.md) | | | |
| Docker containers | [`docker-containers-prometheus`](docker-containers-prometheus.md) | [`docker-containers-influx`](docker-containers-influx.md) | | | |
| Network interface | [`interfaces-prometheus`](interfaces-prometheus.md) | [`interfaces-influx`](interfaces-influx.md) | [`interfaces-zabbix`](interfaces-zabbix.md) | | |

Exceptions: `zabbix-host` and `interfaces-zabbix` require `token` (the Zabbix
API always does); `netdata-host` and `host-glances` have no `host` (the agent is the host),
`host-glances` has `user` and `api` and sparklines from ezDash's own history;
`kubernetes-cluster-*` have no `host`. `mikrotik-mktxp` is vendor specific
and belongs to no family.

Each page lists the parameters, the least-privilege token to create, the
API request ezDash sends and a ready-to-copy tile.
