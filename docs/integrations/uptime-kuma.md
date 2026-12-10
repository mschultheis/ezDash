# Uptime Kuma

Template: `uptime-kuma` · [All integrations](index.md)

Shows how many monitors are up, down and pending, and the total, from Uptime
Kuma's Prometheus metrics (a `list` tile).

- Params: `url` (required), `api_key` (required, secret), `title`.
- Authentication: create an API key (Settings, API Keys) and keep it enabled.
  `/metrics` takes it as the password of HTTP basic authentication with an
  empty user name, which is what the template's `basic_auth` does. A key can
  read the metrics only if the API key feature is enabled in Uptime Kuma.
- Request: `GET /metrics` read with `format: prometheus` (see
  [Prometheus text format](../sources/http.md#prometheus-text-format)). The
  tile counts the samples of `monitor_status` by value: `1` up, `0` down, `2`
  pending (`3` is maintenance and counted only in the total).
- Verification: `docs`. Metric names and values come from Uptime Kuma's
  `server/prometheus.js` and the project wiki
  (https://github.com/louislam/uptime-kuma/wiki/Prometheus-Integration),
  checked 2026-12-10. The fixture is written from them, not from an instance.

```yaml
- template: uptime-kuma
  params:
    url: http://kuma.home.example:3001
    api_key: ${EZDASH_SECRET_KUMA}
```
