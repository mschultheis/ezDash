<p align="center">
  <img src="docs/images/logo.svg" alt="ezDash logo" width="96" height="96">
</p>

<h1 align="center">ezDash</h1>

<p align="center">
  <b>A small, self-hosted dashboard for homelabs.</b><br>
  Live tiles from Prometheus, Zabbix, Netdata, JSON APIs and your own scripts.<br>
  One Go binary, three YAML files, no database.
</p>

<p align="center">
  <a href="docs/getting-started.md">Getting started</a> ·
  <a href="docs/configuration.md">Configuration</a> ·
  <a href="docs/integrations.md">Integrations</a> ·
  <a href="docs/README.md">All docs</a>
</p>

<p align="center">
  <img src="docs/images/dashboard-dark.png" alt="ezDash dashboard in the dark Graphite theme" width="100%">
</p>

ezDash shows live tiles (numbers, sparklines, graphs, up/down checks, lists
and links) in a Bento-style grid. The data comes from
Prometheus/VictoriaMetrics, Zabbix, Netdata, any JSON HTTP API or your own
scripts.

It ships as a single Go binary with the Svelte frontend embedded. It needs no
database and runs in a few tens of megabytes of RAM. You configure it with
three readable YAML files, either by hand or in the built-in editor.

## Screenshots

<table>
  <tr>
    <td width="68%" valign="top">
      <img src="docs/images/dashboard-light.png" alt="Light Daylight theme"><br>
      <sub><b>Daylight theme.</b> Light and dark follow the system, or set them per dashboard.</sub>
    </td>
    <td width="32%" valign="top" rowspan="2">
      <img src="docs/images/mobile.png" alt="Compact view on an iPhone"><br>
      <sub><b>Phone view.</b> A compact layout for iPhone Safari, installable as a PWA.</sub>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="docs/images/kiosk.gif" alt="Kiosk rotating through screens on a 1280x400 rack display"><br>
      <sub><b>Kiosk on a 7.8″ rack display (1280×400).</b> Rotates through screens, never scrolls, and jumps to a tile that turns red.</sub>
    </td>
  </tr>
</table>

The screenshots show the demo config from [`examples/dev`](examples/dev), fed
by the fake sources that `just dev` starts.

## Features

- **Tiles:** `stat` (1–3 values with warn/crit thresholds and a sparkline),
  `timeseries` graphs, `status` (HTTP/TCP up/down), `list` and `link`, all on
  a responsive grid.
- **Sources:** `prometheus` (also VictoriaMetrics), `zabbix`, `netdata`, `http`
  (JSON with a JSONPath subset) and `script` (your own executable).
- **Live updates** over Server-Sent Events, plus a built-in **history store**
  so graphs survive restarts and sources without their own history still
  get graphs.
- **Widget templates:** reusable tiles with parameters. Ready-made ones exist
  for Argo CD, Home Assistant, Longhorn, UniFi, MikroTik, FRITZ!Box, Grafana
  alerts, Technitium, Tailscale, Netdata hosts, Zabbix hosts and more.
- **Authentication:** trusted reverse-proxy headers (oauth2-proxy, Authelia,
  Authentik), a built-in login, or deliberately none (`auth: { mode: none }`).
  Viewers and editors are separate roles.
- **Editor in the browser:** edit tiles, sources and files with validation,
  secret checks and a version history with rollback. JSON schemas are
  provided for editor completion.
- **Languages:** English and German. The UI follows the browser, or you set
  `language:` in `ezdash.yaml`. Adding a language means adding one JSON file.
- **Views:**
  - a compact phone view (tuned for iPhone Safari, installable as a PWA with
    offline support);
  - a kiosk mode for 7.8″/10.1″ rack and wall displays, with rotation, touch
    and kiosk tokens;
  - search, and light/dark themes with your own theme files and
    `custom.css`.
- **Operations:**
  - `/metrics` for Prometheus;
  - `/healthz` and `/readyz` probes;
  - text or JSON logs with secret redaction;
  - `ezdash check` to validate a config before you deploy it;
  - a small Alpine-based container for amd64 and arm64 that runs as non-root
    and includes `sh`, `curl` and `jq` for script sources.

## Quickstart

```sh
docker run -p 8080:8080 -v ezdash:/config ghcr.io/mschultheis/ezdash:<tag>
```

Images are published with `main-<commit>` tags. Pick the newest one from the
[package page](https://github.com/mschultheis/ezDash/pkgs/container/ezdash),
or build your own with `just image-local`.

Open <http://localhost:8080>. On the first start with an empty `/config`
volume, ezDash writes an example configuration there, or copies it from
`/seed` if you mount one. Edit the YAML files and the dashboard picks the
changes up live.

There are also deployment examples:
- Docker Compose: [`deploy/compose.yaml`](deploy/compose.yaml)
- Kubernetes (kustomize): [`deploy/kubernetes`](deploy/kubernetes)

See [Getting started](docs/getting-started.md) for both.

## A first dashboard

`sources.yaml`:

```yaml
sources:
  vm:
    type: prometheus
    url: http://victoria-metrics:8428
```

`dashboard.yaml`:

```yaml
pages:
  - name: Home
    groups:
      - name: Cluster
        show_title: true
        tiles:
          - title: CPU
            widget: stat
            sparkline: true
            values:
              - label: CPU
                source: vm
                query: 100 - avg(rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100
                unit: "%"
                warn: 80
                crit: 95
                max: 100

          - title: Router
            widget: status
            size: s
            check:
              tcp: 192.168.1.1:443
```

Secrets never go into the YAML files. Reference them as
`${EZDASH_SECRET_<NAME>}` (an environment variable) or as
`${file:/secrets/<name>}` (a mounted file). Check a config before deploying
it:

```sh
ezdash check -config ./config
```

## Security note

Without a sign-in method, anyone who can reach the port can see the dashboard,
and editing stays locked. In that case ezDash shows a banner. If you run it on
a trusted home network on purpose, set `auth: { mode: none }` to hide the
banner. Never expose an instance without authentication to the internet. See
[Authentication and editor](docs/auth-and-editor.md).

## Documentation

All documentation lives in [`docs/`](docs/README.md):

| Topic | Page |
| --- | --- |
| Installation (Docker, Compose, Kubernetes) | [Getting started](docs/getting-started.md) |
| Config files, tiles, widgets, secrets | [Configuration](docs/configuration.md) |
| Data sources | [Prometheus](docs/sources/prometheus.md), [Zabbix](docs/sources/zabbix.md), [Netdata](docs/sources/netdata.md), [HTTP](docs/sources/http.md), [Script](docs/sources/script.md), [JSONPath](docs/sources/jsonpath.md) |
| Reusable tiles | [Widget templates](docs/widget-templates.md), [Integrations](docs/integrations.md) |
| Sign-in, roles, editor, rollback | [Authentication and editor](docs/auth-and-editor.md) |
| Phone, kiosk, look | [Mobile](docs/mobile.md), [Kiosk](docs/kiosk.md), [Theming](docs/theming.md) |
| History store | [History](docs/history.md) |
| Running it | [Operations](docs/operations.md) |
| Hacking on ezDash | [Development](docs/development.md) |

## Development

Requires Go 1.27, Node 26 and [just](https://github.com/casey/just).

```sh
just dev     # fake data sources + Go server + Vite dev server on :5173
just test    # go test -race, frontend tests, svelte-check
just build   # frontend build + ./ezdash binary
```

Details: [Development](docs/development.md).

## License

Not decided yet. Until a license is added, all rights are reserved.
