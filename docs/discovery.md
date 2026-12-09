# Discovery

ezDash can read Docker containers and Kubernetes objects. This page covers
the `discovery` section of `ezdash.yaml` and the tile health ezDash reads
from both platforms.

## Settings

```yaml
discovery:
  interval: 60s          # how often providers list their objects
  stale_after: 10m       # a failing provider's tiles are marked stale after this
  docker:
    enabled: true
    endpoint: unix:///var/run/docker.sock   # or tcp://socket-proxy:2375
    health_interval: 15s
  kubernetes:
    enabled: true        # in-cluster only (service account)
    namespaces: [media, tools]              # empty: every namespace the account may list
    kinds: [ingress, ingressroute, service] # default: all three
    health_interval: 30s
```

| Key | Default | Meaning |
| --- | --- | --- |
| `docker.enabled` | `false` | read containers from the Docker API |
| `docker.endpoint` | `unix:///var/run/docker.sock` | `unix:///path` or `tcp://host:port` (a socket proxy) |
| `docker.health_interval` | `15s` | how often container health is read |
| `kubernetes.enabled` | `false` | read objects from the cluster ezDash runs in |
| `kubernetes.namespaces` | all | limit reads to these namespaces |
| `kubernetes.health_interval` | `30s` | how often Service readiness is read |

Changes to `discovery.docker` and `discovery.kubernetes` take effect after a
restart of ezDash.

### Docker access

ezDash only calls `GET /containers/json?all=1`. Mount the socket read-only
(`/var/run/docker.sock:/var/run/docker.sock:ro`) or, better, put a socket
proxy in front that allows containers and nothing else (for example
`CONTAINERS=1` on a Tecnativa-style proxy) and set
`endpoint: tcp://socket-proxy:2375`.

### Kubernetes access

ezDash uses its pod's service account. Apply
`deploy/kubernetes/discovery-rbac.yaml`: it grants `get` and `list` on
Ingresses, IngressRoutes, Services and EndpointSlices, nothing else. With
`namespaces` set, use the namespaced variant in the same file.

With the Helm chart, set `discovery.kubernetes.enabled: true` (and
`discovery.kubernetes.namespaces` for namespaced Roles). The chart then
creates the same RBAC and mounts the service account token. Also enable
`discovery.kubernetes` in `ezdash.yaml` (`config.files`): the chart value only
provides access, the config file switches discovery on. See the
[chart README](https://github.com/mschultheis/ezDash/blob/main/charts/ezdash/README.md).

## Health from Docker and Kubernetes

With a provider enabled, a tile can take its status from the platform
instead of probing the service. This is the simplest status a tile can
have and works for every service, including ones without an API.

**Docker** reads the container's healthcheck (from the Dockerfile or
Compose `healthcheck:`) from the same container list:

| Container | Tile |
| --- | --- |
| running, `(healthy)` | ok |
| running, `(health: starting)` | warn |
| running, `(unhealthy)` | error |
| running, no healthcheck | ok |
| created, restarting | warn |
| exited, dead, paused | error |

**Kubernetes** counts the ready endpoints behind a Service in its
EndpointSlices: all ready is ok, some is warn, none (or no endpoints at all)
is error. An endpoint is ready when its pod passes the readiness probe, so
the tile shows what Kubernetes uses for routing. A pod without a readiness
probe counts as ready once its containers run; a pod failing its liveness
probe is restarted and is not ready meanwhile. Terminating pods are not
counted.

The tile detail names the source and how long the state has lasted, for
example `docker: unhealthy (since 3 min)` or `kubernetes: 1/3 ready (since 2 h)`.

### In dashboard.yaml

```yaml
tiles:
  - { title: Zigbee2MQTT, widget: link, href: https://z2m.home.example, check: { docker: zigbee2mqtt } }
  - { title: Jellyfin, widget: status, check: { kubernetes: media/jellyfin } }
```

`docker` takes the container name, `kubernetes` takes
`<namespace>/<service>`. A check sets exactly one of `http`, `tcp`, `docker`
and `kubernetes`. If the matching provider is not enabled, the tile shows
the error `docker discovery is not enabled` (class `unreachable`) with the
hint to set `discovery.docker.enabled: true`. An unknown name shows
`container "x" not found` or `service ns/x not found`. Until the first
health poll has answered, the tile stays unknown. If the poll fails (socket
gone, RBAC missing), the tile shows `docker: health unavailable` and the
ezDash log has the cause and a hint.

### Discovered tiles

A tile discovered from a container or a Kubernetes object uses platform
health by default: the container itself, or the Service (for an Ingress,
the backend Service of its first rule; for an IngressRoute, the first
service of its first route). The order is:

1. an explicit `ezdash.check` label (`ezdash.io/check` annotation):
   `http`, `http(s)://...` or `tcp://host:port`; `none` turns every check
   off, platform health included;
2. platform health;
3. the `meta.check` of the tile's template.

So a template's HTTP check only applies where no platform health is
available.
