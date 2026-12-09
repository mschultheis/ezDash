# `prometheus` source

Reads PromQL from Prometheus or from any server with the same HTTP API, such
as VictoriaMetrics, Thanos or Mimir.

```yaml
sources:
  vm:
    type: prometheus
    url: http://victoria-metrics:8428      # base URL, without /api/v1
    timeout: 10s                           # optional
    headers:                               # optional, e.g. for a token
      Authorization: Bearer ${EZDASH_SECRET_VM_TOKEN}
```

## Queries

A `query` is plain PromQL.

- **Current values** (`stat`, `list`, sparkline points): ezDash calls
  `/api/v1/query`. If the query returns several series, a `list` tile shows
  one row per series. A `stat` value needs exactly one series: if a query
  returns several, the tile shows the error "query returned N series,
  expected 1". Aggregate in the query, for example with `sum(...)` or
  `avg(...)`.
- **Graphs** (`timeseries`): ezDash calls `/api/v1/query_range` over the
  tile's `range`. Each returned series becomes one line.

```yaml
- title: Memory
  widget: stat
  values:
    - label: RAM
      source: vm
      query: 100 * (1 - sum(node_memory_MemAvailable_bytes) / sum(node_memory_MemTotal_bytes))
      unit: "%"
      warn: 80
      crit: 90
      max: 100

- title: Network
  widget: timeseries
  size: l
  range: 6h
  series:
    - label: in
      source: vm
      query: sum(rate(node_network_receive_bytes_total{device!~"lo|veth.*"}[5m])) * 8
      unit: bit/s
```

Several built-in [widget templates](../widget-templates.md) also query
Prometheus, for example `longhorn`, `mikrotik-mktxp` and `fritzbox-exporter`.
See [Integrations](../integrations/index.md).
