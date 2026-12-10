# Caddy

Template: `caddy` · [All integrations](index.md)

Shows the healthy and unhealthy reverse-proxy upstreams of
[Caddy](https://caddyserver.com) and whether the last config reload worked,
from its Prometheus metrics (a `list` tile). An unhealthy upstream and a
failed reload turn red.

- Params: `url` (required), `path` (default `/metrics`),
  `authorization` (optional, secret: a complete `Authorization` header
  value), `title`.
- Where the metrics come from, either:
    - the **admin API** (`localhost:2019` by default). It has no
      authentication, and Caddy only answers requests whose `Host` is one
      of its listen addresses, so bind `admin` to an address ezDash can
      reach (for example `admin 192.0.2.10:2019`). Anyone who reaches that
      port can also change or stop Caddy, so keep it off untrusted networks;
    - or, better, the **`metrics` handler** on a site of its own, for
      example `:2020 { metrics }`, optionally behind `basic_auth`: then
      set `authorization` to `Basic <base64 of user:password>`.
- Values: `caddy_reverse_proxy_upstreams_healthy` (one sample per static
  upstream, `1` healthy, `0` unhealthy) and
  `caddy_config_last_reload_successful`. Both exist without the `metrics`
  global option; upstreams only appear when a `reverse_proxy` is
  configured.
- Left out: request counts (the `caddy_http_*` metrics need the `metrics`
  global option and are counted per handler, so a plain sum would count a
  request several times) and the version (Caddy does not report it over
  HTTP).
- Source: [Caddy metrics docs](https://caddyserver.com/docs/metrics),
  [admin API](https://caddyserver.com/docs/api) and the
  [`admin` option](https://caddyserver.com/docs/caddyfile/options#admin),
  and the source at v2.11.9 (`admin.go`, `metrics.go`,
  `modules/caddyhttp/reverseproxy/metrics.go`), read 2026-12-11.
- Verification: `source` (`meta.verified`): written from the documentation and
  the source code and tested against fixtures shaped like the answers the code
  produces; not yet run against a live service. Reports from real
  installations are welcome.

```yaml
- template: caddy
  params:
    url: http://caddy.home.example:2020
```
