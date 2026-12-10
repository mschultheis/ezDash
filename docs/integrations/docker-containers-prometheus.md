# Docker containers (Prometheus)

Template: `docker-containers-prometheus` · [All integrations](index.md) · [Family `docker-containers`](index.md#monitoring-families)

Family `docker-containers`, backend `prometheus`. Running containers, CPU and RAM of a Docker host (a `list` tile with sparkline), from [cAdvisor](https://github.com/google/cadvisor) in Prometheus or a compatible server.

- Params: `url` (required), `host` (required, the `instance` label without the port), `job` (default `cadvisor`), `token` (optional, secret; sent as `Authorization: Bearer <token>`), `title` (default the host).
- Only series with a non-empty `name` label are counted (Docker containers, not systemd cgroups). A container counts as running when cAdvisor saw it in the last 120 s. CPU is in percent of one core (200 = two cores busy).
- Queries (sent as they are; `$timeFilter` and `$interval` are filled by ezDash):
  - `count((time() - container_last_seen{job="cadvisor",instance=~"<host>(:[0-9]+)?",name!=""}) < 120)`
  - `100 * sum(rate(container_cpu_usage_seconds_total{...}[5m]))`
  - `sum(container_memory_working_set_bytes{...})`
- Sparkline: the tile has `sparkline: true`, so the same queries run as range
  queries for the graph (no separate `series`).
- cAdvisor needs access to the container runtime to label series with `name`.
  Recent cAdvisor versions look up Docker containers through containerd, so
  mount `/run/containerd` (next to `/var/run/docker.sock`) into the cAdvisor
  container; without it every series lacks `name` and the tile shows
  `no_value`.
- Verification: `live` (`meta.verified`), against cAdvisor v0.55.1 in Prometheus 3.16.0, 2026-12-10.

```yaml
- template: docker-containers-prometheus
  params:
    url: http://prometheus.home.example:9090
    host: docker01
```
