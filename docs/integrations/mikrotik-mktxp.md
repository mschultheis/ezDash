# MikroTik via mktxp

Template: `mikrotik-mktxp` · [All integrations](index.md)

Ports up, received traffic, CPU load and temperature of a RouterOS device
exported by [mktxp](https://github.com/akpw/mktxp) (a `list` tile).

- Params: `url` (required, Prometheus-compatible base URL), `router`
  (required, the `routerboard_name` label), `title` (default: the router).
- Metrics: `mktxp_interface_running`, `mktxp_interface_rx_byte_total`
  (interfaces `ether*`/`sfp*`), `mktxp_system_cpu_load`,
  `mktxp_system_cpu_temperature` (falls back to
  `mktxp_system_board_temperature1`).
- Verification: `live` (`meta.verified`), against mktxp 2.1.1 with VictoriaMetrics, 2026-12-10.

```yaml
- template: mikrotik-mktxp
  params:
    url: http://vmsingle-vm.monitoring.svc:8428
    router: mikrotik-sw1
```
