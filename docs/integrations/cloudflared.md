# Cloudflare Tunnel (cloudflared)

Template: `cloudflared` · [All integrations](index.md)

Shows the edge connections, the proxied requests, the request errors and the
version of one cloudflared connector, from its local metrics server (a
`list` tile). Fewer than one connection turns red, and the status dot uses
`/ready` (200 while at least one connection is up, 503 otherwise). For the
state of all tunnels of an account, see
[Cloudflare Tunnels (API)](cloudflare-tunnels.md).

- Params: `url` (required, the metrics server), `title`. No
  authentication: the metrics server has none.
- Metrics address: by default cloudflared listens on `localhost` (on
  `0.0.0.0` in its container image) on the first free port of 20241–20245,
  and logs `Starting metrics server on ...`. To reach it from ezDash, set a
  fixed address: `--metrics 0.0.0.0:20241` or `metrics: 0.0.0.0:20241` in
  the config file.
- Values from `GET /metrics` (Prometheus format):
  `cloudflared_tunnel_ha_connections` (usually 4),
  `cloudflared_tunnel_total_requests` and
  `cloudflared_tunnel_request_errors` (totals since cloudflared started, not
  rates) and the `version` label of `build_info`.
- Source: [Tunnel observability](https://developers.cloudflare.com/tunnel/observability/),
  and the cloudflared source at 2026.12.0 (`metrics/metrics.go`,
  `metrics/readiness.go`, `proxy/metrics.go`,
  `connection/metrics.go`), read 2026-12-11.
- Verification: `source` (`meta.verified`): written from the documentation and
  the source code and tested against fixtures shaped like the answers the code
  produces; not yet run against a live service. Reports from real
  installations are welcome.

```yaml
- template: cloudflared
  params:
    url: http://tunnel.home.example:20241
```
