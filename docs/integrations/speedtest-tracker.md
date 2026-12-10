# Speedtest Tracker

Template: `speedtest-tracker` · [All integrations](index.md)

Shows download, upload and ping of the latest result of
[Speedtest Tracker](https://docs.speedtest-tracker.dev/) and whether it was
healthy (a `list` tile; an unhealthy result turns red).

- Params: `url` (required), `token` (required, secret), `title`.
- Token: an API token (Admin, API Tokens) with only the **Read Results**
  ability (`results:read`). ezDash sends `Authorization: Bearer <token>` and
  `Accept: application/json` (the API answers `406` without it).
- Request: `GET /api/v1/results/latest` (`data.download_bits` and
  `data.upload_bits` in bit/s, `data.ping`, `data.healthy` shown as `1` or
  `0`). Needs Speedtest Tracker 1.1 or later (the first release with `/api/v1`).
- Uncertain: the API spec describes the answer as the result object itself,
  while the source wraps it as `{"data": <result>, "message": "ok"}`; the
  template follows the source. The spec gives no unit for `ping`; the tile
  shows it as milliseconds, as Speedtest Tracker's own UI does. The latest
  result may still be running or have failed; then `healthy` is empty.
- Icon: none bundled, the dashboard-icons set has only a PNG.
- Source: [Speedtest Tracker API docs](https://docs.speedtest-tracker.dev/api/authorization)
  (with the per-endpoint OpenAPI spec) and the source at tag v1.15.3, read
  2026-12-11.
- Verification: `docs` (`meta.verified`): written from the documentation only and
  tested against fixtures shaped like the documented answers; not yet run
  against a live service. Reports from real installations are welcome.

```yaml
- template: speedtest-tracker
  params:
    url: http://speedtest.home.example:8080
    token: ${EZDASH_SECRET_SPEEDTEST}
```
