# Zigbee2MQTT

Template: `zigbee2mqtt` · [All integrations](index.md)

A link tile for Zigbee2MQTT with a liveness check (a `link` tile, no values). The
tile opens Zigbee2MQTT and shows green while `<url>/` answers with a 2xx status.

- Params: `url` (required), `title`.
- Why no values: Zigbee2MQTT publishes device data over MQTT and its frontend talks to the backend over a websocket; it has no HTTP/JSON endpoint to poll. Values would need an MQTT source or a websocket source, which ezDash does not have.
- Status in Docker and Kubernetes: when the tile is [discovered](../discovery.md)
  from a container or Service, its status comes from the Compose healthcheck
  or the Kubernetes readiness probes, not from this HTTP check (an explicit
  `ezdash.check` label still wins). The HTTP check is the default for tiles
  in `dashboard.yaml` without `check: { docker: ... }`.
- Verification: `docs`. The frontend (port 8080 by default, https when `ssl_cert` and `ssl_key` are set) serves its static page without authentication even with `auth_token` set, see https://www.zigbee2mqtt.io/guide/configuration/frontend.html. Icon: none; the Zigbee2MQTT icon of dashboard-icons is a badge that renders as a blob in the mono style, so the template has no bundled icon (add `zigbee2mqtt.svg` to `<config>/icons/`), checked 2026-12-10.

```yaml
- template: zigbee2mqtt
  params:
    url: http://zigbee2mqtt.home.example:8080
```
