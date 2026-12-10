# Cockpit

Template: `cockpit` · [All integrations](index.md)

A link tile for Cockpit with a liveness check (a `link` tile, no values). The
tile opens Cockpit and shows green while `<url>/ping` answers with a 2xx status.

- Params: `url` (required), `title`.
- Why no values: Cockpit's data (metrics, services, logs) flows over its websocket channel protocol after a login; it has no HTTP/JSON API to poll. Values would need a websocket source with Cockpit's session login.
- Status in Docker and Kubernetes: when the tile is [discovered](../discovery.md)
  from a container or Service, its status comes from the Compose healthcheck
  or the Kubernetes readiness probes, not from this HTTP check (an explicit
  `ezdash.check` label still wins). The HTTP check is the default for tiles
  in `dashboard.yaml` without `check: { docker: ... }`.
- Verification: `docs`. `/ping` answers `{"service": "cockpit"}` without authentication (`cockpit_handler_ping` in https://github.com/cockpit-project/cockpit, `src/ws/cockpithandlers.c`). Cockpit serves https with a self-signed certificate by default, which the check does not accept: install a trusted certificate or set `check` to a `tcp` check on port 9090, checked 2026-12-10.

```yaml
- template: cockpit
  params:
    url: https://server.home.example:9090
```
