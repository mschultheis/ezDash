# Service integrations

Built-in [widget templates](widget-templates.md) for common homelab services.
Each one needs a base `url` and a secret (`${EZDASH_SECRET_<NAME>}` or
`${file:<path>}`). Give the secret the least privilege the service offers.

All templates here use an `http` source, so the secret is only ever sent to
the host of the `url` you give (see
[Where secrets may go](widget-templates.md#where-secrets-may-go)). Error texts
show `HTTP <code>` only, never the token.

## Argo CD (`argocd`)

Shows the number of applications and how many are `Synced`, `OutOfSync` and
`Degraded` (a `list` tile).

- Params: `url` (required), `token` (required, secret), `title`.
- Token: create a local account with API key capability and only the
  `applications, get, */*, allow` policy (read-only), then generate a token
  (`argocd account generate-token --account <name>`).
- Request: `GET /api/v1/applications?fields=items.status.sync.status,items.status.health.status`
  with `Authorization: Bearer <token>`; the `fields` parameter keeps the
  response small.
- Source of the API facts: Argo CD API docs (https://argo-cd.readthedocs.io/en/stable/developer-guide/api-docs/,
  via Context7 `/websites/argo-cd_readthedocs_io_en_stable`), checked 2026-12-08.
  The docs confirm the endpoint, the Bearer header and the `items` list; the
  `fields` filter and the field names `status.sync.status` / `status.health.status`
  follow the Application resource and are not spelled out on that page.

```yaml
- template: argocd
  params:
    url: https://argocd.example.com
    token: ${EZDASH_SECRET_ARGOCD}
```

## Grafana alerts (`grafana-alerts`)

Shows how many Grafana-managed alerts are firing and pending.

- Params: `url` (required), `token` (required, secret), `title`.
- Token: a service account with the **Viewer** role is enough to read alert
  state; create a token for it (`glsa_...`).
- Request: `GET /api/prometheus/grafana/api/v1/alerts` with
  `Authorization: Bearer <token>`. `Firing` counts alerts whose `state` is
  exactly `Alerting`, `Pending` those with state `Pending`.
- Limitation: Grafana appends the reason to some states, e.g. `Alerting (Error)`
  or `Normal (NoData)`. The path filter compares exactly, so these are **not
  counted**.
- Source: Grafana source, `pkg/services/ngalert/api/prom.go` (Context7
  `/grafana/grafana`), checked 2026-12-08.

```yaml
- template: grafana-alerts
  params:
    url: https://grafana.example.com
    token: ${EZDASH_SECRET_GRAFANA}
```

## Home Assistant (`home-assistant`)

Shows the state of up to three entities.

- Params: `url` (required), `token` (required, secret), `entity_1` (required),
  `entity_2`, `entity_3`, `label_1` ... `label_3` (default: the entity id),
  `unit_1` ... `unit_3`, `title`. A value is only shown when its `entity_n` is
  set. A stat tile shows at most three values, hence the limit of three entities.
- Token: a long-lived access token (profile page, "Security"). Home Assistant
  has no read-only token; create the token under a non-admin user to limit the
  damage if it leaks.
- Request: `GET /api/states/<entity_id>`, value `$.state`. A numeric state
  (`"21.5"`) is shown as a number, anything else (`on`, `home`) as text. To show
  an attribute such as a weather temperature, define your own source in
  `sources.yaml` and query `/api/states/weather.home $.attributes.temperature`.
- Source: Home Assistant REST API docs (https://developers.home-assistant.io/docs/api/rest/),
  checked 2026-12-08.

```yaml
- template: home-assistant
  params:
    url: http://homeassistant.local:8123
    token: ${EZDASH_SECRET_HA}
    entity_1: sensor.living_room_temperature
    label_1: Living room
    unit_1: "°C"
    entity_2: binary_sensor.front_door
    label_2: Front door
```

## UniFi Network (`unifi`)

Shows WAN status, the number of wired (LAN) and wireless (WLAN) clients and the
number of adopted devices (a `list` tile).

- Params: `url` (required), `key` (required, secret), `site` (default
  `default`), `title`.
- Key: create an API key in the console (Integrations, "Create New API Key");
  it is sent as the `X-API-KEY` header. Keys are read-write for the Network
  application, so keep them secret.
- Request: `GET /api/s/<site>/stat/health` (`wan`, `lan`, `wlan` subsystems).
  `Devices` sums `num_adopted` over all subsystems.
- UniFi OS consoles (UDM, UCG, Cloud Key Gen2+) serve the Network application
  below `/proxy/network`: put it into `url`, e.g.
  `https://unifi.example.com/proxy/network`. Classic controller software uses
  the plain base URL.
- Self-signed certificates: a template source that carries a secret may not
  turn off certificate checks, so the template cannot offer that. Define a plain
  `http` source in `sources.yaml` with `insecure_tls: true` and build the tile
  yourself:

  ```yaml
  # sources.yaml
  sources:
    unifi:
      type: http
      url: https://192.168.1.1/proxy/network
      insecure_tls: true
      headers:
        X-API-KEY: ${EZDASH_SECRET_UNIFI}
  ```

  Better: import the controller's CA certificate so verification can stay on.
- Source: UniFi API client docs (Context7 `/art-of-wifi/unifi-api-client`:
  `X-API-KEY` header, `/proxy/network` prefix, `/api/s/{site}/stat/health`),
  checked 2026-12-08. `stat/health` is not part of Ubiquiti's official
  documented API and its fields may change between Network versions.

```yaml
- template: unifi
  params:
    url: https://unifi.example.com/proxy/network
    key: ${EZDASH_SECRET_UNIFI}
```
