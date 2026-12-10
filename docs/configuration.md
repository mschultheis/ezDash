# Configuration

ezDash reads three YAML files from the config directory: `/config` by default,
or the path in `EZDASH_CONFIG_DIR`.

| File | Required | Content |
| --- | --- | --- |
| `ezdash.yaml` | no | General settings: title, theme, refresh interval, auth, history, search, metrics |
| `sources.yaml` | yes, once a tile reads data | Named data sources |
| `dashboard.yaml` | yes | Pages, groups and tiles, plus kiosk profiles |

Two more things can live in the same directory:
- `widgets/<name>.yaml`: your own [widget templates](widget-templates.md);
- theme files and `custom.css`: see [Theming](theming.md).

ezDash watches the files and reloads them live. If the new config is invalid,
the previous one stays active and the error is logged.
Validate a config with `ezdash check -config DIR`.

Fully commented examples of all three files are in
[`examples/config`](https://github.com/mschultheis/ezDash/tree/main/examples/config). A large real-world config is in
[`examples/homelab`](https://github.com/mschultheis/ezDash/tree/main/examples/homelab).

## ezdash.yaml

```yaml
title: Home              # header and browser tab; default "Home"
theme: graphite          # graphite (dark), daylight (light), or {dark: ..., light: ...}
default_interval: 30s    # tile refresh when a tile sets no interval
language: auto           # UI language: auto (browser), en or de; see below
auth: { ... }            # sign-in, roles, proxies: see auth-and-editor.md
history: { ... }         # on-disk history: see history.md
search:
  url: https://duckduckgo.com/?q={q}   # web search fallback: see mobile.md
metrics:
  enabled: true          # /metrics: see operations.md
  public: false
icon_style: mono         # mono (theme colour) or brand; icons, remote icons: see theming.md
icons: { remote: true }  # fetch unknown icon names from dashboard-icons through the server
discovery: { ... }       # tiles from Docker labels / Kubernetes annotations: see discovery.md
```

### Language

The UI is available in English and German. The language is chosen in this
order:

1. `?lang=en` or `?lang=de` in the address. The browser remembers the choice;
   `?lang=auto` forgets it.
2. `language:` in `ezdash.yaml`, if set to `en` or `de`.
3. The browser's preferred languages.
4. English.

Numbers and dates follow the UI language. If the browser's own region matches
the language (for example `en-GB`), its formats are used.

Only the UI is translated. Your own page, group, tile and value names appear
exactly as you write them.

Durations use Go syntax: `10s`, `5m`, `6h`. History settings also accept
days, such as `7d`.

## sources.yaml

```yaml
sources:
  vm:                          # name used by tiles
    type: prometheus           # prometheus | zabbix | netdata | influxdb | http | script
    url: http://victoria-metrics:8428
    timeout: 10s               # optional
    headers:                   # optional, for HTTP-based sources
      Authorization: Bearer ${EZDASH_SECRET_VM_TOKEN}
```

Each type has its own page with its fields and query syntax:
[prometheus](sources/prometheus.md), [zabbix](sources/zabbix.md),
[netdata](sources/netdata.md), [influxdb](sources/influxdb.md),
[http](sources/http.md),
[script](sources/script.md).

## dashboard.yaml

The structure is pages → groups → tiles. Pages are tabs. Groups are labelled
sections of the grid on a page.

```yaml
pages:
  - name: Home
    groups:
      - name: Network
        show_title: true       # show the group name (default false)
        tiles:
          - id: router         # optional stable id (generated if omitted)
            title: Router
            icon: R            # optional: 1-2 characters or an emoji
            href: https://192.168.1.1   # optional: click target
            widget: status
            size: s
            interval: 30s
            check:
              http: https://192.168.1.1   # or tcp: host:port
            keywords: [gateway, firewall] # optional, for search
            mobile: { size: m }           # optional phone placement

kiosks:                        # optional, see kiosk.md
  rack: { interval: 20s }
```

### Widgets

| Widget | Shows | Main fields |
| --- | --- | --- |
| `stat` | 1–3 numbers, optional sparkline | `values`, `sparkline`, `range` (sparkline window, default 1h) |
| `timeseries` | a line graph | `series`, `range` (default 6h) |
| `status` | up/down of a check | `check:` with one of `http: URL`, `tcp: host:port`, `docker: <container>`, `kubernetes: <namespace>/<service>` |
| `list` | one row per item, status dot, value, optional sparkline | `values` (up to 20), see [list](widgets/list.md) |
| `link` | a shortcut, with a status dot when it has a `check` | `href`, optional `check` |

A tile can also be a template instead of a widget:
`template: <name>` with `params:`. See
[Widget templates](widget-templates.md).

### A lean dashboard: name, link and health only

![Lean start page: service names, links and health dots](images/dashboard-lean.png)

For a plain start page without numbers or graphs, use `link` tiles with a
`check`. Each tile shows the name (it opens `href`) and a green or red
status dot. A failing check also counts in the header summary and, in a
kiosk, brings its screen forward.

```yaml
pages:
  - name: Apps
    groups:
      - name: Infrastructure
        tiles:
          - { title: Grafana,  widget: link, size: s, href: https://grafana.home.example,  check: { http: https://grafana.home.example/api/health } }
          - { title: Proxmox,  widget: link, size: s, href: https://pve.home.example:8006, check: { tcp: pve.home.example:8006 } }
          - { title: Wiki,     widget: link, size: s, href: https://wiki.home.example }   # no check: no dot
```

A `status` tile does the same, but also shows "reachable · 12 ms" or the
error in its body.

A `check` sets exactly one of `http`, `tcp`, `docker` or `kubernetes`.
For compatibility, `dashboard.yaml` still loads two older forms with a
warning in the log: `http` and `tcp` together (only `http` runs) and an
empty `check: {}` (no check). The editor does not save them. With
`docker: <container name>` or `kubernetes: <namespace>/<service>` the dot
comes from the container's healthcheck or the Service's ready endpoints
instead of a probe, which suits services without an API. These two need the
matching discovery provider; see
[Discovery: health from Docker and Kubernetes](discovery.md#health-from-docker-and-kubernetes).

```yaml
          - { title: Zigbee2MQTT, widget: link, href: https://z2m.home.example, check: { docker: zigbee2mqtt } }
          - { title: Dozzle,      widget: link, href: https://logs.home.example, check: { kubernetes: tools/dozzle } }
```

### Values and series

`values` (for `stat` and `list`) and `series` (for `timeseries`) use the same
fields:

```yaml
values:
  - label: CPU
    source: vm               # name from sources.yaml
    query: 100 - avg(rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100
    unit: "%"
    decimals: 0
    warn: 80                 # amber above this value
    crit: 95                 # red above this value
    max: 100                 # scale for the bar
    below: false             # true: amber/red when the value is BELOW warn/crit
```

What a `query` looks like depends on the source type.

### Sizes

The desktop grid has 8 columns.

| `size` | Columns × rows |
| --- | --- |
| `s` | 2 × 1 |
| `m` (default) | 2 × 2 |
| `l` | 4 × 2 |
| `xl` | 8 × 2 |
| `WxH` | free, W 1–8, H 1–6 (e.g. `3x2`) |

On a phone, ezDash places tiles on a 6-track grid automatically. Override the
placement per tile with `mobile: { size: ..., hide: true }`. See
[Mobile](mobile.md).

## Secrets

Never write secret values into the YAML files. Reference them instead:

- `${EZDASH_SECRET_<NAME>}` reads that environment variable.
- `${file:/secrets/<name>}` reads a file below the secrets directory
  (`/secrets`, or `EZDASH_SECRETS_DIR`). The path must be absolute and inside
  that directory.

No other forms exist. Secret values never appear in API responses, logs,
error messages. The editor checks secret references when you save, and
`ezdash check` resolves every reference without printing it.
