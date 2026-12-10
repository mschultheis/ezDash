# Kubernetes cluster (InfluxDB)

Template: `kubernetes-cluster-influx` · [All integrations](index.md) · [Family `kubernetes-cluster`](index.md#monitoring-families)

Family `kubernetes-cluster`, backend `influx`. Nodes ready, running pods, container restarts, CPU and RAM of a cluster (a `list` tile with sparkline), from Telegraf in InfluxDB.

- Params: `url` (required), `database` (default `telegraf`), `token` (optional, secret; sent as `Authorization: Token <token>`), `title`.
- InfluxDB: the [`influxdb` source](../sources/influxdb.md) sends InfluxQL to `/query` (1.x; 2.x needs a DBRP mapping for the bucket; 3.x). For
  basic auth (1.x) write the source in `sources.yaml` and build the tile by hand.
- Needs the Telegraf input [`kube_inventory`](https://github.com/influxdata/telegraf/tree/master/plugins/inputs/kube_inventory) plus `cpu` and `mem`.
- CPU and RAM cover every host that writes `cpu` and `mem` into the database, not only cluster nodes.
- InfluxQL cannot return 0 for an empty selection, so there is no failed-pod count (the Prometheus variant has one); the tile shows the sum of the container restarts instead.
- Nodes and pods are counted with a sub-query over the last value per node or pod. Node readiness is the `condition` / `status` tag pair of `kubernetes_node`.
- Queries (sent as they are; `$timeFilter` and `$interval` are filled by ezDash):
  - `SELECT count("r") FROM (SELECT last("status_condition") AS "r" FROM "kubernetes_node" WHERE "condition" = 'Ready' AND "status" = 'True' AND $timeFilter GROUP BY "node_name", time($interval)) WHERE $timeFilter GROUP BY time($interval)`
  - `SELECT count("r") FROM (SELECT last("state_code") AS "r" FROM "kubernetes_pod_container" WHERE "phase" = 'Running' AND ... GROUP BY "namespace", "pod_name", time($interval)) ...`
  - `SELECT sum("r") FROM (SELECT last("restarts_total") AS "r" FROM "kubernetes_pod_container" ... GROUP BY "namespace", "pod_name", "container_name", time($interval)) ...`
  - `SELECT 100 - mean("usage_idle") FROM "cpu" WHERE "cpu" = 'cpu-total' AND $timeFilter GROUP BY time($interval)`
  - `SELECT mean("used_percent") FROM "mem" WHERE $timeFilter GROUP BY time($interval)`
- Sparkline: the tile has `sparkline: true`, so the same queries run as range
  queries for the graph (no separate `series`).
- Verification: `docs`. Names come from the kube_inventory README; the node readiness tags are described there only loosely, so compare with your own `SHOW TAG VALUES` output. Checked 2026-12-10. The tests serve fixtures and
  compare the exact queries sent, including one range query; no live server was
  queried.

```yaml
- template: kubernetes-cluster-influx
  params:
    url: http://influxdb.home.example:8086
```
