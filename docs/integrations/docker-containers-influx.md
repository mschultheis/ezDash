# Docker containers (InfluxDB)

Template: `docker-containers-influx` · [All integrations](index.md) · [Family `docker-containers`](index.md#monitoring-families)

Family `docker-containers`, backend `influx`. Running containers, CPU and RAM of a Docker host (a `list` tile with sparkline), from Telegraf `inputs.docker` in InfluxDB.

- Params: `url` (required), `host` (required, the `host` tag), `database` (default `telegraf`), `token` (optional, secret; sent as `Authorization: Token <token>`), `title` (default the host).
- InfluxDB: the [`influxdb` source](../sources/influxdb.md) sends InfluxQL to `/query` (1.x; 2.x needs a DBRP mapping for the bucket; 3.x). For
  basic auth (1.x) write the source in `sources.yaml` and build the tile by hand.
- CPU is the sum of `usage_percent` over the containers (percent of one core), RAM the sum of `usage`; both use a sub-query with the mean per container so several samples per interval are not added up.
- Queries (sent as they are; `$timeFilter` and `$interval` are filled by ezDash):
  - `SELECT mean("n_containers_running") FROM "docker" WHERE "host" = '<host>' AND $timeFilter GROUP BY time($interval)`
  - `SELECT sum("c") FROM (SELECT mean("usage_percent") AS "c" FROM "docker_container_cpu" WHERE "host" = '<host>' AND "cpu" = 'cpu-total' AND ... GROUP BY "container_name", time($interval)) ...`
  - `SELECT sum("m") FROM (SELECT mean("usage") AS "m" FROM "docker_container_mem" WHERE "host" = '<host>' AND ... GROUP BY "container_name", time($interval)) ...`
- Sparkline: the tile has `sparkline: true`, so the same queries run as range
  queries for the graph (no separate `series`).
- Verification: `docs`. Measurements, tags and fields come from the Telegraf docker input README. Checked 2026-12-10. The tests serve fixtures and
  compare the exact queries sent, including one range query; no live server was
  queried.

```yaml
- template: docker-containers-influx
  params:
    url: http://influxdb.home.example:8086
    host: docker01
```
