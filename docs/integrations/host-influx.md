# Host (InfluxDB)

Template: `host-influx` · [All integrations](index.md) · [Family `host`](index.md#monitoring-families)

Family `host`, backend `influx`. CPU, RAM and 1-minute load of a host monitored by Telegraf (a `stat` tile with sparkline), read from InfluxDB with InfluxQL.

- Params: `url` (required), `host` (required, the `host` tag), `database` (default `telegraf`), `token` (optional, secret; sent as `Authorization: Token <token>`), `title` (default the host).
- InfluxDB: the [`influxdb` source](../sources/influxdb.md) sends InfluxQL to `/query` (1.x; 2.x needs a DBRP mapping for the bucket; 3.x). For
  basic auth (1.x) write the source in `sources.yaml` and build the tile by hand.
- Needs the Telegraf inputs `cpu` (with `totalcpu`), `mem` and `system`.
- Queries (sent as they are; `$timeFilter` and `$interval` are filled by ezDash):
  - `SELECT 100 - mean("usage_idle") FROM "cpu" WHERE "cpu" = 'cpu-total' AND "host" = '<host>' AND $timeFilter GROUP BY time($interval)`
  - `SELECT mean("used_percent") FROM "mem" WHERE "host" = '<host>' AND $timeFilter GROUP BY time($interval)`
  - `SELECT mean("load1") FROM "system" WHERE "host" = '<host>' AND $timeFilter GROUP BY time($interval)`
- Sparkline: the tile has `sparkline: true`, so the same queries run as range
  queries for the graph (no separate `series`).
- Verification: `docs`. Measurement and field names come from the Telegraf cpu, mem and system input plugin READMEs. Checked 2026-12-10. The tests serve fixtures and
  compare the exact queries sent, including one range query; no live server was
  queried.

```yaml
- template: host-influx
  params:
    url: http://influxdb.home.example:8086
    host: nas01
    token: ${EZDASH_SECRET_INFLUX}   # optional
```
