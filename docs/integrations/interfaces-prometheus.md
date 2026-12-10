# Network interface (Prometheus)

Template: `interfaces-prometheus` · [All integrations](index.md) · [Family `interfaces`](index.md#monitoring-families)

Family `interfaces`, backend `prometheus`. Link state, traffic and input errors of one network interface of a device scraped by [snmp_exporter](https://github.com/prometheus/snmp_exporter) with the `if_mib` module (a `list` tile with sparkline).

- Params: `url` (required), `host` (required, the `instance` label without the port, e.g. `192.0.2.10`), `interface` (required, the `ifName` label), `job` (default `snmp`), `token` (optional, secret; sent as `Authorization: Bearer <token>`), `title`.
- Link is `ifOperStatus` (1 = up, 2 = down, 7 = lowerLayerDown); the value turns red when it is above 1 (`crit: 1`).
- Queries (sent as they are; `$timeFilter` and `$interval` are filled by ezDash):
  - `ifOperStatus{job="snmp",instance=~"<host>(:[0-9]+)?",ifName="<interface>"}`
  - `rate(ifHCInOctets{...}[5m]) * 8`
  - `rate(ifHCOutOctets{...}[5m]) * 8`
  - `rate(ifInErrors{...}[5m])`
- Sparkline: the tile has `sparkline: true`, so the same queries run as range
  queries for the graph (no separate `series`).
- Verification: `live` (`meta.verified`), against snmp_exporter 0.31.0 (if_mib) and Net-SNMP 5.9.5 in Prometheus 3.16.0, 2026-12-10.

```yaml
- template: interfaces-prometheus
  params:
    url: http://prometheus.home.example:9090
    host: 192.0.2.10
    interface: eth0
```
