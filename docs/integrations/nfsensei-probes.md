# Ping and DNS probes

Template: `nfsensei-probes` · [All integrations](index.md)

Ping and DNS availability (1 h average) and latency, from blackbox exporter
probes in a Prometheus-compatible store (a `list` tile).

- Params: `url` (required, a Prometheus-compatible base URL), `device`
  (default `nfsensei`, the `device` label of the probes), `title`.
- Queries use `probe_success{job="blackbox-icmp"}`,
  `probe_icmp_duration_seconds{phase="rtt"}`,
  `probe_success{job="blackbox-dns"}` and
  `probe_duration_seconds{job="blackbox-dns"}`. Jobs named differently need a
  copy of the template under `widgets/`.
- Verification: `live` (`meta.verified`), against blackbox_exporter v0.29.1 with VictoriaMetrics, 2026-12-10.

```yaml
- template: nfsensei-probes
  params:
    url: http://vmsingle-vm.monitoring.svc:8428
```
