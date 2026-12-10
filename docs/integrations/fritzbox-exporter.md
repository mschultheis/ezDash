# FRITZ!Box via fritz_exporter

Template: `fritzbox-exporter` · [All integrations](index.md)

Uptime, WAN download/upload rate and DSL sync rate of a FRITZ!Box exported by
[fritz_exporter](https://github.com/pdreker/fritz_exporter) (a `list` tile).

- Params: `url` (required, Prometheus-compatible base URL), `title`.
- Metrics: `fritz_uptime`, `fritz_wan_datarate{direction="rx|tx"}` (bytes/s),
  `fritz_dsl_datarate{direction="rx",type="curr"}` (kbit/s, shown as bit/s).
  The metric names come from the exporter's capability source, checked
  2026-12-08; the unit suffixes the Prometheus client library appends
  (`_total`, `_seconds`, `_bytes`) were not verified, so the queries accept
  those variants. Copy the template to `widgets/` if your exporter differs.
- Template only: no FRITZ!Box exporter runs in the reference cluster.
- Verification: `docs` (`meta.verified`); see Source above.

```yaml
- template: fritzbox-exporter
  params:
    url: http://prometheus.example.com:9090
```
