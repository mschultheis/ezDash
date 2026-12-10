# Kubernetes cluster (Prometheus)

Template: `kubernetes-cluster-prometheus` · [All integrations](index.md)

Family `kubernetes-cluster`, backend `prometheus`. Shows the nodes that are
ready, the running and the failed pods, the CPU load and the RAM usage of a
cluster (a `list` tile), read from Prometheus or a compatible server
(VictoriaMetrics, Thanos, Mimir).

- Params: `url` (required), `token` (optional, secret; sent as
  `Authorization: Bearer <token>`), `title`. Leave `token` out for a server
  without authentication.
- Needs [kube-state-metrics](https://github.com/kubernetes/kube-state-metrics)
  and [node_exporter](https://github.com/prometheus/node_exporter) scraped by
  that server.
- Queries (PromQL, instant):
  - `sum(kube_node_status_condition{condition="Ready",status="true"})`
  - `sum(kube_pod_status_phase{phase="Running"})`
  - `sum(kube_pod_status_phase{phase=~"Failed|Unknown"}) or vector(0)`
  - `100 * (1 - avg(rate(node_cpu_seconds_total{mode="idle"}[5m])))`
  - `100 * (1 - sum(node_memory_MemAvailable_bytes) / sum(node_memory_MemTotal_bytes))`
- The tile has `sparkline: true`: the same queries run as range queries for the graph.
- CPU and RAM cover every node_exporter target of the server, not only cluster
  nodes. Write your own tile with a `prometheus` source to narrow that down.
- Verification: `docs`. Metric names and labels come from the
  kube-state-metrics documentation (node and pod metrics) and the node_exporter
  CPU and memory collectors, checked 2026-12-10. The tests check the exact
  PromQL sent, not a live server.

```yaml
- template: kubernetes-cluster-prometheus
  params:
    url: http://prometheus.monitoring.svc:9090
    token: ${EZDASH_SECRET_PROM}   # optional
```
