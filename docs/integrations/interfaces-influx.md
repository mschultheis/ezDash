# Network interface (InfluxDB)

Template: `interfaces-influx` · [All integrations](index.md) · [Family `interfaces`](index.md#monitoring-families)

Family `interfaces`, backend `influx`. Traffic, input errors and input drops of one network interface of a host monitored by Telegraf `inputs.net` (a `list` tile with sparkline).

- Params: `url` (required), `host` (required, the `host` tag), `interface` (required, the `interface` tag), `database` (default `telegraf`), `token` (optional, secret; sent as `Authorization: Token <token>`), `title`.
- InfluxDB: the [`influxdb` source](../sources/influxdb.md) sends InfluxQL to `/query` (1.x; 2.x needs a DBRP mapping for the bucket; 3.x). For
  basic auth (1.x) write the source in `sources.yaml` and build the tile by hand.
- Telegraf's `net` input has no link state, so this variant shows drops instead of Link.
- Queries (sent as they are; `$timeFilter` and `$interval` are filled by ezDash):
  - `SELECT non_negative_derivative(mean("bytes_recv"), 1s) * 8 FROM "net" WHERE "host" = '<host>' AND "interface" = '<interface>' AND $timeFilter GROUP BY time($interval)`
  - `the same with "bytes_sent", "err_in" and "drop_in" (the last two without * 8)`
- Sparkline: the tile has `sparkline: true`, so the same queries run as range
  queries for the graph (no separate `series`).
- Verification: `docs`. Measurement, tags and fields come from the Telegraf net input README. Checked 2026-12-10. The tests serve fixtures and
  compare the exact queries sent, including one range query; no live server was
  queried.

```yaml
- template: interfaces-influx
  params:
    url: http://influxdb.home.example:8086
    host: nas01
    interface: eth0
```
