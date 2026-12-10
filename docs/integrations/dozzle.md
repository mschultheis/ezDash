# Dozzle

Template: `dozzle` · [All integrations](index.md)

A link tile for Dozzle with a liveness check (a `link` tile, no values). The
tile opens Dozzle and shows green while `<url>/healthcheck` answers with a 2xx status.

- Params: `url` (required), `title`.
- Why no values: Dozzle streams container logs over server-sent events and its API is an internal one for its own UI; there is nothing to poll for a number. A value would need an SSE or websocket source.
- Status in Docker and Kubernetes: when the tile is [discovered](../discovery.md)
  from a container or Service, its status comes from the Compose healthcheck
  or the Kubernetes readiness probes, not from this HTTP check (an explicit
  `ezdash.check` label still wins). The HTTP check is the default for tiles
  in `dashboard.yaml` without `check: { docker: ... }`.
- Verification: `docs`. `GET /healthcheck` returns 200 while Dozzle can reach a Docker host and 500 otherwise, see https://dozzle.dev/guide/healthcheck, checked 2026-12-10.

```yaml
- template: dozzle
  params:
    url: http://dozzle.home.example:8080
```
