# ezDash

ezDash is a small, self-hosted dashboard for homelabs. It shows live tiles
(numbers, sparklines, graphs, up/down checks and links) in a Bento-style grid,
fed from Prometheus-compatible sources and simple HTTP/TCP checks. It ships as a
single Go binary with the Svelte frontend embedded, runs happily in a few tens
of megabytes of RAM and works as a PWA on desktop and iPhone.

The goal is a dashboard you configure with a few readable YAML files and that
still looks good without fiddling: one container, no database, no JavaScript
build on your side.

## Status

| Milestone | Scope | State |
|-----------|-------|-------|
| M1 | Prometheus / VictoriaMetrics source, HTTP/TCP checks, Bento UI (Graphite theme), live updates via SSE, PWA manifest | done |
| M2 | History storage, `http` and `script` sources, `list` widget | planned |
| M3 | Zabbix, Netdata, widget templates, service integrations | planned |
| M4 | Login (proxy header + built-in), editor, version history, JSON schema | planned |
| M5 | Full theming engine, PWA service worker, detail view, search, metrics, Homepage acceptance test | planned |

> **M1: read-only, no login.** Anyone who can reach the port can see the
> dashboard. Do not expose it to the internet; keep it on your LAN or behind a
> VPN or an authenticating reverse proxy.

## Quickstart

```sh
docker run -p 8080:8080 -v ezdash:/config ghcr.io/mschultheis/ezdash
```

Open <http://localhost:8080>. On first start with an empty `/config` volume,
ezDash writes an example configuration there (or copies it from `/seed` if you
mount one). Edit the YAML files in the volume; changes are picked up live.

The container runs as uid 65532. Named volumes (as above) work as-is; a host
bind mount for `/config` must be owned by that uid
(`sudo chown -R 65532:65532 ./config`).

A `compose.yaml` is in [`deploy/`](deploy/compose.yaml).

## Configuration

Three YAML files live in the config directory (`/config`, override with
`EZDASH_CONFIG_DIR`).

`ezdash.yaml` (optional):

```yaml
title: Home
theme: graphite
default_interval: 30s
```

`sources.yaml`:

```yaml
sources:
  vm:
    type: prometheus          # also works with VictoriaMetrics
    url: http://victoria-metrics:8428
    # headers:
    #   Authorization: Bearer ${EZDASH_SECRET_VM_TOKEN}
    timeout: 10s
```

`dashboard.yaml`:

```yaml
pages:
  - name: Home
    groups:
      - name: Demo
        show_title: true
        tiles:
          - title: ezDash
            widget: link
            size: s
            href: https://github.com/mschultheis/ezdash

          - title: ezDash health
            widget: status
            size: s
            interval: 30s
            check:
              http: http://localhost:8080/healthz   # or: tcp: host:port

          - title: CPU
            widget: stat
            size: m
            sparkline: true
            values:
              - label: CPU
                source: vm
                query: 100 - avg(rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100
                unit: "%"
                decimals: 0
                warn: 80
                crit: 95
                max: 100
```

Sizes are `s` (2x1), `m` (2x2, default), `l` (4x2), `xl` (8x2). A `stat` tile
shows 1 to 3 `values:`. A value turns amber above `warn` and red above `crit`
(with `below: true`: below them). A `timeseries` tile takes `series:` (each
with `label`, `source`, `query`) and `range:` (default `6h`). A tile `icon:` is
1–2 characters or an emoji (named icon sets come later); without one the
first letter of the title is shown. See the commented examples in
[`examples/config`](examples/config) for every field.

A complete real-world config (a homelab rebuild, checked with `ezdash check`)
is in [`examples/homelab`](examples/homelab).

Other environment variables: `EZDASH_SEED_DIR` (`/seed`), `EZDASH_SECRETS_DIR`
(`/secrets`), `EZDASH_LISTEN` (`:8080`). Health endpoints: `/healthz` (liveness)
and `/readyz` (readiness).

## Secrets

Never write secrets into the YAML files. Reference them instead:

- `${EZDASH_SECRET_<NAME>}` reads the environment variable of that name.
- `${file:<path>}` reads a file below the secrets directory (`/secrets`). The
  path must be absolute and inside that directory, e.g. a file mounted at
  `/secrets/vm_token` is referenced as `${file:/secrets/vm_token}`.

Those are the only two forms. Secret values never appear in API responses, logs
or error messages.

## Authentication & editor

Sign in via a trusted reverse proxy (oauth2-proxy, Authelia, Authentik) or a
built-in login; editors change tiles, sources and files in the browser, with
validation, secret-reference checks and a rollback history. Without
authentication the dashboard is view-only. See
[Authentication and editor](docs/auth-and-editor.md); `ezdash hash-password`
creates the login hash, `ezdash schema -out DIR` (`just schema`) writes JSON
schemas for editor completion.

## Zabbix

Source type `zabbix` reads item history (up to 48 h) and trends from the
Zabbix JSON-RPC API. Create an API token in Zabbix and reference it as a secret:

```yaml
sources:
  zbx:
    type: zabbix
    url: https://zabbix.example.com
    token: ${EZDASH_SECRET_ZABBIX_TOKEN}
```

A query is `<host>:<item key>`, e.g. `nas01:system.cpu.util`; a `*` in the key
searches for several items. See [docs/widget-templates.md](docs/widget-templates.md).

## Netdata

Source type `netdata` queries the Netdata v1 data API (`/api/v1/data`); the
bearer `token` is optional:

```yaml
sources:
  nd:
    type: netdata
    url: http://nas:19999
```

Queries are `chart` or `chart{dim1,dim2}`, optionally wrapped in `sum(...)`,
`abs(...)` or `pct(...)`, e.g. `pct(system.ram{used})`. Values keep Netdata's
chart units (`net.*` is kilobits/s). See
[docs/widget-templates.md](docs/widget-templates.md).

## Widget templates

Instead of repeating sources and queries, a tile can use a template with
parameters. Built-in templates are `netdata-host` and `zabbix-host`:

```yaml
- template: zabbix-host
  params:
    url: https://zabbix.example.com
    token: ${EZDASH_SECRET_ZABBIX_TOKEN}
    host: nas01
```

Your own templates go into `widgets/<name>.yaml` in the config directory. The
file format, parameter rules and error messages are described in
[docs/widget-templates.md](docs/widget-templates.md).

## Kubernetes

A ready-to-adapt example (Deployment, Service, PVC, hardened security context,
probes) is in [`deploy/kubernetes`](deploy/kubernetes):

```sh
kubectl kustomize deploy/kubernetes     # inspect
```

Create your own Secret with `EZDASH_SECRET_*` keys (the Deployment references a
placeholder named `ezdash-secrets`) and optionally a ConfigMap mounted at
`/seed`. Because the config PVC is ReadWriteOnce, the Deployment uses the
`Recreate` strategy with a single replica.

## Development

Requires Go 1.27, Node 26 and [just](https://github.com/casey/just).

```sh
just dev     # fake Prometheus + Go server (examples/dev) + Vite dev server on :5173
just test    # go test -race, frontend tests, svelte-check
just build   # frontend build + ./ezdash binary
just schema  # write the JSON schemas to schema/
just image   # multi-arch (amd64 + arm64) container build
```

## Documentation

- [Operations](docs/operations.md): environment variables, metrics, logs, proxies, volumes
- [Integrations](docs/integrations.md): ready-made widget templates for common services
- [Authentication and editor](docs/auth-and-editor.md): roles, proxy and login, editing, rollback
- [Theming](docs/theming.md): theme files, `theme: {dark, light}`, `?theme=`, `custom.css`
- [Kiosk](docs/kiosk.md): wall-display profiles, tokens, touch operation
- [Mobile, search and offline](docs/mobile.md): compact view, `mobile:`, `keywords:`, PWA

## History, http, script, list

- [History](docs/history.md): on-disk time-series history behind graphs
- [`list` widget](docs/widgets/list.md)
- [`http` source](docs/sources/http.md)
- [`script` source](docs/sources/script.md)
- [JSONPath subset](docs/sources/jsonpath.md)

License: not yet decided.
