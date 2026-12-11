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
  <a href="https://github.com/mschultheis/ezDash/actions/workflows/ci.yml"><img src="https://github.com/mschultheis/ezDash/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/mschultheis/ezDash/actions/workflows/codeql.yml"><img src="https://github.com/mschultheis/ezDash/actions/workflows/codeql.yml/badge.svg?branch=main" alt="CodeQL"></a>
  <a href="https://github.com/mschultheis/ezDash/releases/latest"><img src="https://img.shields.io/github/v/release/mschultheis/ezDash?sort=semver&amp;display_name=tag&amp;color=4f46e5" alt="Latest release"></a>
  <a href="https://github.com/mschultheis/ezDash/pkgs/container/ezdash"><img src="https://img.shields.io/badge/ghcr.io-ezdash-2496ED?logo=docker&amp;logoColor=white" alt="Container image"></a>
  <a href="https://mschultheis.github.io/ezDash/"><img src="https://img.shields.io/badge/docs-online-4f46e5?logo=materialformkdocs&amp;logoColor=white" alt="Documentation"></a>
  <br>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/mschultheis/ezDash?logo=go&amp;logoColor=white" alt="Go version"></a>
  <a href="https://codecov.io/gh/mschultheis/ezDash"><img src="https://codecov.io/gh/mschultheis/ezDash/branch/main/graph/badge.svg" alt="Coverage"></a>
  <a href="https://github.com/mschultheis/ezDash/actions/workflows/lint.yml"><img src="https://github.com/mschultheis/ezDash/actions/workflows/lint.yml/badge.svg?branch=main" alt="golangci-lint"></a>
  <a href="https://svelte.dev"><img src="https://img.shields.io/badge/Svelte-5-FF3E00?logo=svelte&amp;logoColor=white" alt="Svelte 5"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/mschultheis/ezDash"><img src="https://api.scorecard.dev/projects/github.com/mschultheis/ezDash/badge" alt="OpenSSF Scorecard"></a>
  <a href="https://www.bestpractices.dev/projects/17987"><img src="https://www.bestpractices.dev/projects/17987/badge" alt="OpenSSF Best Practices"></a>
  <a href="https://www.conventionalcommits.org"><img src="https://img.shields.io/badge/Conventional%20Commits-1.0.0-fe5196?logo=conventionalcommits&amp;logoColor=white" alt="Conventional Commits"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/mschultheis/ezDash?color=blue" alt="License: Apache 2.0"></a>
</p>

<p align="center">
  <a href="#quickstart">Quickstart</a> ·
  <a href="#set-it-up-with-an-ai-assistant">AI setup prompt</a> ·
  <a href="docs/getting-started.md">Getting started</a> ·
  <a href="docs/configuration.md">Configuration</a> ·
  <a href="docs/integrations/index.md">Integrations</a> ·
  <a href="https://mschultheis.github.io/ezDash/">Docs site</a>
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

### Lean start page

Not every dashboard needs numbers and graphs. With `link` tiles and a health
`check`, a page shows only your services: name, link and a green or red dot.

<p align="center">
  <img src="docs/images/dashboard-lean.png" alt="Lean start page with service names, links and health dots only" width="100%">
</p>

```yaml
- { title: Grafana, widget: link, size: s, href: https://grafana.example.com, check: { http: https://grafana.example.com/api/health } }
- { title: NAS,     widget: link, size: s, href: https://nas.example.com,     check: { tcp: nas.example.com:443 } }
```

See [A lean dashboard](docs/configuration.md#a-lean-dashboard-name-link-and-health-only).

The screenshots show the demo config from [`examples/dev`](examples/dev), fed
by the fake sources that `just dev` starts.

## Features

- **Lean or detailed:** a plain start page with names, links and health
  dots, a full monitoring dashboard, or both on separate pages.
- **Tiles:** `stat` (1–3 values with warn/crit thresholds and a sparkline),
  `timeseries` graphs, `status` (HTTP/TCP up/down), `list` and `link`, all on
  a responsive grid.
- **Sources:** `prometheus` (also VictoriaMetrics), `zabbix`, `netdata`, `http`
  (JSON with a JSONPath subset) and `script` (your own executable).
- **Live updates** over Server-Sent Events, plus a built-in **history store**
  so graphs survive restarts and sources without their own history still
  get graphs.
- **Integrations:** reusable tiles with parameters. Ready-made ones exist
  for Proxmox, Jellyfin, Pi-hole, Argo CD, Home Assistant, UniFi, Traefik,
  Longhorn, MikroTik and many more (see the
  [catalog](docs/integrations/index.md)), with a catalog and a connection
  test in the editor.
- **Discovery:** tiles from Docker labels and Kubernetes annotations
  (Ingress, Traefik IngressRoute, Service), with the container's or
  Service's own health as status. See [Discovery](docs/discovery.md).
- **Authentication:** native OpenID Connect sign-in (authentik, Keycloak,
  Authelia, WSO2, …), trusted reverse-proxy headers (oauth2-proxy, Authelia,
  authentik), a built-in login, or deliberately none (`auth: { mode: none }`).
  Viewers and editors are separate roles. Sources can fetch OAuth2 tokens
  themselves, keyless with a Kubernetes service account token.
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
docker run -d --name ezdash -p 8080:8080 -v ezdash:/config ghcr.io/mschultheis/ezdash:latest
```

Images for amd64 and arm64 are on
[GHCR](https://github.com/mschultheis/ezDash/pkgs/container/ezdash): `latest`
and version tags (`0.2.3`, `0.2`) from [releases](https://github.com/mschultheis/ezDash/releases),
`edge` from the newest `main`. Binaries for Linux and macOS are
attached to every release.

Open <http://localhost:8080>. On the first start with an empty `/config`
volume, ezDash writes an example configuration there, or copies it from
`/seed` if you mount one. Edit the YAML files and the dashboard picks the
changes up live.

There are also deployment examples:
- Docker Compose: [`deploy/compose.yaml`](deploy/compose.yaml)
- Kubernetes with Helm: [`charts/ezdash`](charts/ezdash)
  ```sh
  helm install ezdash oci://ghcr.io/mschultheis/charts/ezdash -n ezdash --create-namespace
  ```
- Kubernetes with kustomize: [`deploy/kubernetes`](deploy/kubernetes)

See [Getting started](docs/getting-started.md) for all of them.

## Set it up with an AI assistant

Using Claude Code, Codex, Cursor or another assistant that can run commands?
Copy this prompt into it. It contains everything the assistant needs to
install ezDash and build a first dashboard for your services with you.

```text
Set up ezDash for me: a small self-hosted homelab dashboard
(https://github.com/mschultheis/ezDash, image ghcr.io/mschultheis/ezdash:latest,
listens on port 8080, config in /config, runs as uid 65532).

Read these docs first and follow them over anything you remember:
- https://raw.githubusercontent.com/mschultheis/ezDash/main/docs/getting-started.md
- https://raw.githubusercontent.com/mschultheis/ezDash/main/docs/configuration.md
- https://raw.githubusercontent.com/mschultheis/ezDash/main/docs/integrations/index.md
  (then the page of each integration you use, linked from there)
- https://raw.githubusercontent.com/mschultheis/ezDash/main/docs/auth-and-editor.md
- https://raw.githubusercontent.com/mschultheis/ezDash/main/deploy/compose.yaml
- for Kubernetes: https://raw.githubusercontent.com/mschultheis/ezDash/main/charts/ezdash/README.md

Then work through these steps and ask me whenever a choice is mine:
1. Find out how I want to run it: Docker, Docker Compose or Kubernetes
   (check what is installed), and on which host and port.
2. Ask which services belong on the dashboard. Offer to list them from
   `docker ps` or `kubectl get ingress -A` first, but only with my OK.
3. Ask which style I want:
   - lean: per service a tile with name, link and health dot only:
     { title: Grafana, widget: link, size: s, href: https://grafana.home.example,
       check: { http: https://grafana.home.example/api/health } }
   - detailed: numbers and graphs from Prometheus/VictoriaMetrics, Zabbix,
     Netdata or JSON APIs. Use the ready-made widget templates from
     integrations/index.md for known apps (Argo CD, Home Assistant, UniFi, ...).
4. Ask how people sign in: auth: { mode: none } only for a trusted home
   network, otherwise the built-in login (hash via `ezdash hash-password`),
   OpenID Connect (auth.oidc) or reverse-proxy headers.
5. Write ezdash.yaml, sources.yaml and dashboard.yaml into a config folder.
   Start each file with
   # yaml-language-server: $schema=https://raw.githubusercontent.com/mschultheis/ezDash/main/schema/<file>.schema.json
   (<file> = ezdash, sources or dashboard).
   Never write tokens or passwords into YAML: use ${EZDASH_SECRET_<NAME>}
   (environment variable) or ${file:/secrets/<name>} (mounted file). Tell me
   which secrets to set; do not invent values and do not ask me to paste them.
6. Validate before starting:
   docker run --rm -v "$PWD/config:/config" ghcr.io/mschultheis/ezdash:latest check -config /config -allow-missing-secrets
   Fix every error it reports.
7. Start ezDash with the config mounted (deploy/compose.yaml, or on
   Kubernetes the Helm chart oci://ghcr.io/mschultheis/charts/ezdash with
   the files in config.files), check http://<host>:8080/healthz
   and open the dashboard.
8. Finish with a short summary: what runs where, which files you wrote,
   and what is left for me (secrets, DNS, reverse proxy, TLS).
```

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

All documentation lives in [`docs/`](docs/overview.md) and is published at
<https://mschultheis.github.io/ezDash/>:

| Topic | Page |
| --- | --- |
| Installation (Docker, Compose, Helm, kustomize) | [Getting started](docs/getting-started.md) |
| Config files, tiles, widgets, secrets | [Configuration](docs/configuration.md) |
| Data sources | [Prometheus](docs/sources/prometheus.md), [Zabbix](docs/sources/zabbix.md), [Netdata](docs/sources/netdata.md), [HTTP](docs/sources/http.md), [Script](docs/sources/script.md), [JSONPath](docs/sources/jsonpath.md) |
| Reusable tiles | [Widget templates](docs/widget-templates.md), [Integrations](docs/integrations/index.md) |
| Write, use and contribute an integration | [Write your own integration](docs/integrations/custom.md) |
| Tiles from Docker labels and Kubernetes annotations | [Discovery](docs/discovery.md) |
| Sign-in, roles, editor, rollback | [Authentication and editor](docs/auth-and-editor.md) |
| Phone, kiosk, look | [Mobile](docs/mobile.md), [Kiosk](docs/kiosk.md), [Theming](docs/theming.md) |
| History store | [History](docs/history.md) |
| Running it | [Operations](docs/operations.md) |
| Hacking on ezDash | [Development](docs/development.md) |

## Contributing

Contributions are welcome: bug reports, widget templates for more services,
translations, docs and code. Read [CONTRIBUTING.md](CONTRIBUTING.md) first.
Commits follow [Conventional Commits](https://www.conventionalcommits.org);
the [changelog](CHANGELOG.md) is generated from them. Please report security
problems privately, see [SECURITY.md](SECURITY.md).

## Development

Requires Go 1.27, Node 26 and [just](https://github.com/casey/just).

```sh
just dev     # fake data sources + Go server + Vite dev server on :5173
just test    # go test -race, frontend tests, svelte-check
just build   # frontend build + ./ezdash binary
```

Details: [Development](docs/development.md).

## License

ezDash is licensed under the [Apache License 2.0](LICENSE).
