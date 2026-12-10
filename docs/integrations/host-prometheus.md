# Host (Prometheus)

Template: `host-prometheus` · [All integrations](index.md) · [Family `host`](index.md#monitoring-families)

Family `host`, backend `prometheus`. CPU, RAM and 1-minute load of a Linux host scraped by [node_exporter](https://github.com/prometheus/node_exporter) (a `stat` tile with sparkline), read from Prometheus or a compatible server (VictoriaMetrics, Thanos, Mimir).

- Params: `url` (required), `host` (required, the `instance` label without the port, e.g. `nas01`), `job` (default `node`), `token` (optional, secret; sent as `Authorization: Bearer <token>`), `title` (default the host).
- The `instance` label is matched as `<host>(:<port>)?`, so `nas01` matches `nas01:9100`.
- Queries (sent as they are; `$timeFilter` and `$interval` are filled by ezDash):
  - `100 * (1 - avg(rate(node_cpu_seconds_total{job="node",instance=~"<host>(:[0-9]+)?",mode="idle"}[5m])))`
  - `100 * (1 - node_memory_MemAvailable_bytes{...} / node_memory_MemTotal_bytes{...})`
  - `node_load1{job="node",instance=~"<host>(:[0-9]+)?"}`
- Sparkline: the tile has `sparkline: true`, so the same queries run as range
  queries for the graph (no separate `series`).
- Verification: `docs`. Metric names come from the node_exporter cpu, meminfo and loadavg collectors. Checked 2026-12-10. The tests serve fixtures and
  compare the exact queries sent, including one range query; no live server was
  queried.

```yaml
- template: host-prometheus
  params:
    url: http://prometheus.home.example:9090
    host: nas01
```
