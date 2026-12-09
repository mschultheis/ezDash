# Service integrations

Built-in [widget templates](../widget-templates.md) for common homelab services.
Each one needs a base `url` and a secret (`${EZDASH_SECRET_<NAME>}` or
`${file:<path>}`). Give the secret the least privilege the service offers.

All templates here use an `http` source, so the secret is only ever sent to
the host of the `url` you give (see
[Where secrets may go](../widget-templates.md#where-secrets-may-go)). Error texts
show `HTTP <code>` only, never the token.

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

Each page lists the parameters, the least-privilege token to create, the
API request ezDash sends and a ready-to-copy tile.
