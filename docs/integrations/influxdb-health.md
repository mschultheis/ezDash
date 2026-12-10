# InfluxDB health

Template: `influxdb-health` · [All integrations](index.md)

Shows the status (`pass` or `fail`), version and message of an InfluxDB 2.x
server from its `/health` endpoint (a `list` tile). The tile's default check
is the same endpoint. For querying data use the
[InfluxDB source](../sources/influxdb.md).

- Params: `url` (required), `title`.
- Request (`GET`, no authentication): `/health` answers
  `{"name","message","status","checks","version","commit"}`. A failing server
  answers HTTP 503 with the same body, which the tile shows as a `server`
  error.
- InfluxDB 1.x: it has `/ping` (HTTP 204, version only in the
  `X-Influxdb-Version` header) and no `/health` body. ezDash does not read
  headers, so use a link tile with a check instead:
  `{ id: influx, title: InfluxDB, widget: link, href: "http://influxdb.home.example:8086", check: { http: "http://influxdb.home.example:8086/ping" } }`.
- Verification: `source`. The response schema is `HealthCheck` in the InfluxDB
  OpenAPI contract
  (https://github.com/influxdata/openapi, `contracts/ref/oss.yml`), checked
  2026-12-10. The fixtures are written from it, not from a server.

```yaml
- template: influxdb-health
  params:
    url: http://influxdb.home.example:8086
```
