# Discovery

ezDash can turn Docker containers and Kubernetes objects into tiles. You
label a container or annotate an Ingress; ezDash reads the labels, builds a
tile like one from `dashboard.yaml` and shows it, with the platform's own
health as its status. This page covers the `discovery` section of
`ezdash.yaml`, the labels and annotations, the rules for merging discovered
tiles with `dashboard.yaml`, secrets, health and troubleshooting.

Writing or contributing an integration template is a different topic, see
[Write your own integration](integrations/custom.md). A discovered tile can
use any template with `ezdash.template` and `ezdash.param.<name>`.

## Settings

```yaml
discovery:
  interval: 60s          # how often providers list their objects
  stale_after: 10m       # a failing provider's tiles are marked stale after this
  homepage_compat: false # also read Homepage labels, see below
  docker:
    enabled: true
    endpoint: unix:///var/run/docker.sock   # or tcp://socket-proxy:2375
    health_interval: 15s
  kubernetes:
    enabled: true        # in-cluster only (service account)
    namespaces: [media, tools]              # empty: every namespace the account may list
    kinds: [ingress, ingressroute, service] # default: all three
    health_interval: 30s
  secrets:
    allow: []            # secrets a discovered tile may use, see "Secrets"
```

| Key | Default | Meaning |
| --- | --- | --- |
| `interval` | `60s` | how often providers list their objects |
| `stale_after` | `10m` | after this long without a successful poll the provider's tiles are marked stale (kept, not removed) |
| `homepage_compat` | `false` | also read Homepage labels, see [Homepage compatibility](#homepage-compatibility) |
| `docker.enabled` | `false` | read containers from the Docker API |
| `docker.endpoint` | `unix:///var/run/docker.sock` | `unix:///path` or `tcp://host:port` (a socket proxy) |
| `docker.health_interval` | `15s` | how often container health is read |
| `kubernetes.enabled` | `false` | read objects from the cluster ezDash runs in |
| `kubernetes.namespaces` | all | limit reads to these namespaces |
| `kubernetes.kinds` | all three | any of `ingress`, `ingressroute`, `service` |
| `kubernetes.health_interval` | `30s` | how often Service readiness is read |
| `secrets.allow` | empty | see [Secrets](#secrets-in-discovered-tiles) |

Providers poll the platform every `interval`; there are no watch streams.
A provider that fails (API down, RBAC missing) keeps its last good tiles, so
they do not flicker away. The error shows in the editor's Discovery panel,
and after `stale_after` the tiles are marked stale.

Changing `discovery.docker`, `discovery.kubernetes`, `interval` or
`homepage_compat` takes effect on the next configuration reload, without a
restart of ezDash. It restarts the providers, so discovered tiles briefly
disappear until the first poll of the new providers has answered. Changing
only `secrets.allow` re-merges the tiles and does not restart the providers.

## Labels and annotations

The same keys work as Docker labels and Kubernetes annotations. Docker uses
the prefix `ezdash.`, Kubernetes `ezdash.io/` (for example
`ezdash.io/group`). An object is only read if `enable` is the string
`"true"`.

| Key | Meaning |
| --- | --- |
| `enable` | must be `"true"`, otherwise the object is ignored |
| `id` | tile id; default `docker.<container>` or `k8s.<kind>.<namespace>.<name>` |
| `page` | page name; default the first page; an unknown name adds a page at the end |
| `group` | group name; default `Discovered`; added to the page if missing |
| `order` | integer, default 0; sorts inside a group, then by title |
| `title` | tile title; default the container, Ingress or Service name |
| `icon` | icon name, emoji or 1-2 characters, see [Theming](theming.md#icons) |
| `description` | text under the title |
| `href` | link; Kubernetes default: first host of the Ingress or IngressRoute (`https` if it has TLS); none for Services and containers |
| `size` | tile size, as in `dashboard.yaml` |
| `check` | `http` (check the href), `http(s)://...`, `tcp://host:port` or `none`; see [health](#discovered-tiles) |
| `template` | integration name; without it the tile is a `link` tile |
| `param.<name>` | a template param, for example `ezdash.param.url` |

Param values from labels and annotations must not contain quotes (`'`,
`"`), backslashes, backticks or line breaks; templates place them in query
strings and paths. `dashboard.yaml` params have no such limit.

An unknown key or an invalid value (`order: x`) skips the object and is
reported in the Discovery panel and in the log with the key at fault.

Ids are fixed from the first release because pins and history use them. A
tile of `dashboard.yaml` with the same id wins over a discovered one, and two
discovered objects with the same id are both skipped.

### Docker

```yaml
services:
  zigbee2mqtt:
    image: koenkk/zigbee2mqtt
    labels:
      ezdash.enable: "true"
      ezdash.title: Zigbee2MQTT
      ezdash.group: Home automation
      ezdash.href: https://z2m.home.example
      ezdash.icon: zigbee2mqtt
```

The tile status is the container's: running, healthy, unhealthy, stopped.
Without `ezdash.check` no HTTP request is sent.

### Kubernetes

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: jellyfin
  namespace: media
  annotations:
    ezdash.io/enable: "true"
    ezdash.io/group: Media
    ezdash.io/icon: jellyfin
    ezdash.io/template: jellyfin
    ezdash.io/param.url: http://jellyfin.media.svc:8096
    ezdash.io/param.api_key: ${EZDASH_SECRET_JELLYFIN_KEY}
```

The same annotations work on a Traefik `IngressRoute` (the href is the first
``Host(`...`)`` of its routes) and on a `Service`. A Service has no default
href, because cluster DNS cannot be reached from a browser: set
`ezdash.io/href`, or the tile has no link.

`ezdash.io/param.api_key` above only works if the secret is on the
allow list, see below. Annotations are visible to everybody who can read the
object, so never put a secret value there, only a reference.

## Merge rules

- Discovered tiles are added to `dashboard.yaml`; they never change tiles
  that are already there. Same id: the tile of `dashboard.yaml` wins and the
  discovered one shows as "overridden" in the Discovery panel.
- Placement: `page` (default the first page), `group` (default `Discovered`).
  An existing group of that name gets the tiles appended, otherwise a new
  group is added at the end of the page. New pages and groups are created in
  name order, tiles inside a group sort by `order`, title and id.
- A discovered tile that fails validation (unknown template, missing param,
  a secret that is not allowed) is skipped, not fatal. The rest of the
  dashboard loads.
- In edit mode a discovered tile carries a marker with its source object. It
  cannot be edited in place: the API answers `409` for edits and deletes of a
  discovered id. Change the label or annotation instead, or pin the tile.
- **Pin**: the editor's Discovery panel has a Pin button per placed tile. It
  copies the tile into `dashboard.yaml` with the same id, into the page and
  group where discovery had placed it. From then on the file's tile wins; the discovered one is shown as
  overridden. A pinned tile keeps its platform health (as `check: { docker: ... }`
  or `{ kubernetes: ... }`) or its explicit check. Secret params stay
  references.

## Docker access

ezDash only calls `GET /containers/json?all=1`. With `all=1` stopped
containers are listed too, so a labelled container that exited keeps a red
tile instead of disappearing.

Mounting `/var/run/docker.sock` into the ezDash container is
**root-equivalent on the host**, even with `:ro` (the mount flag does not
restrict the API). Put a socket proxy in front that allows the container
list and nothing else. `deploy/compose.yaml` has the service commented out:

```yaml
services:
  socket-proxy:
    image: tecnativa/docker-socket-proxy:latest   # pin a version or digest
    environment:
      CONTAINERS: 1      # the only thing ezDash needs
      POST: 0            # no writes
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
    restart: unless-stopped
  ezdash:
    # ...
    depends_on: [socket-proxy]
```

with `endpoint: tcp://socket-proxy:2375` in `ezdash.yaml`. Do not publish the
proxy's port on the host. If you accept the risk of a direct mount, mount the
socket read-only and make sure the container user may read it.

## Kubernetes access

ezDash uses its pod's service account and the in-cluster API address; there
is no kubeconfig support. Apply `deploy/kubernetes/discovery-rbac.yaml`: it
grants `get` and `list` on Ingresses, IngressRoutes, Services and
EndpointSlices, nothing else (no `watch`, no secrets). The file also has a
namespaced Role and RoleBinding variant for `kubernetes.namespaces`.

The service account token is only mounted when needed. With the raw
manifests, uncomment `serviceAccountName: ezdash` and
`automountServiceAccountToken: true` in `deploy/kubernetes/deployment.yaml`.
If you use a NetworkPolicy with egress rules, allow the API server
(`kubectl get endpoints kubernetes`), see the commented example in
`deploy/kubernetes/networkpolicy.yaml`.

With the Helm chart, set `discovery.kubernetes.enabled: true` (and
`discovery.kubernetes.namespaces` for namespaced Roles). The chart then
creates the same RBAC and mounts the token. Also enable
`discovery.kubernetes` in `ezdash.yaml` (`config.files`): the chart value only
provides access, the config file switches discovery on. See the
[chart README](https://github.com/mschultheis/ezDash/blob/main/charts/ezdash/README.md).

The IngressRoute kind needs the Traefik CRDs. If they are not installed, that
kind is skipped (the Discovery panel shows `kind ingressroute: CRD not
installed`) and the other kinds are listed as usual. A kind the account may
not list (`403`) is skipped the same way; with `kubernetes.namespaces` set,
only the refusing namespace is skipped (`kind ingress in namespace tools:
forbidden ...`). An API server that answers `401`, `429` or `5xx` fails the
whole poll instead, so the last good tiles stay.

## Secrets in discovered tiles

Anyone who can annotate an Ingress or start a labelled container can make
the ezDash server request any URL it can reach and show values extracted
from the answer on the dashboard. Only enable discovery where the authors of
labels and annotations are trusted. Secrets stay protected: such a person
must not be able to read ezDash's secrets, so discovered tiles follow
stricter rules than `dashboard.yaml`:

- A secret param accepts only `${EZDASH_SECRET_<NAME>}` references that are
  listed in `discovery.secrets.allow`. `${file:...}` is never accepted. The
  default list is empty, so by default a discovered tile cannot use any
  secret.
- Because the author of the annotation also writes the `url` param, each
  entry names the hosts the secret may be sent to. A discovered tile whose
  URL host is not listed for that secret is skipped.
- Optionally an entry lists the Kubernetes `namespaces` that may use the
  secret. An entry with namespaces is never available to Docker containers.

```yaml
discovery:
  secrets:
    allow:
      - secret: EZDASH_SECRET_JELLYFIN_KEY
        hosts: [jellyfin.media.svc, jellyfin.home.example:8443]
        namespaces: [media]          # Kubernetes only; omitted: any namespace
```

Hosts are ASCII host names or IP addresses (case-insensitive), without
scheme, path or wildcards. An entry without a port matches that host on any
port. **An entry with a port requires exactly that port in the URL**, and a
URL without an explicit port does not match it (`https://j.home.example` does
not match `j.home.example:443`). The secret is checked against every field of
the tile's sources, so it cannot leave through another field.
`discovery.kubernetes.namespaces` limits which namespaces can place tiles at
all.

## Homepage compatibility

With `discovery.homepage_compat: true`, objects that carry Homepage labels
are read as well: `gethomepage.dev/enabled: "true"` on Kubernetes, a
`homepage.group` label on Docker. Only `name` (the title), `group`, `href`,
`icon` and `description` are used; every `widget.*` key and everything else
is ignored, so Homepage widget secrets never reach a tile. An object with
`ezdash.enable: "true"` is read with its ezDash keys instead.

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

## Troubleshooting

ezDash logs one line per change, not per poll. Lines about labels and
provider failures start with `discovery`; lines about a tile that failed the
merge read `discovery: <object>: skipped: <reason>`. Fields are `key=value` in text
format. The same errors show in the editor's Discovery panel with their hint.
Secrets are never logged.

| Log line | Cause and fix |
| --- | --- |
| `discovery enabled provider=docker health_interval=15s` | info: the provider started. |
| `discovery provider=docker objects=7 tiles=5 skipped=2` | info after every change: how many labelled objects were seen, how many became tiles, how many are skipped (see the `skipped object` lines). |
| `discovery provider unavailable ... error="kubernetes discovery: not running in a cluster (no service account token)"` | `discovery.kubernetes.enabled` outside Kubernetes. Run ezDash in the cluster or disable it. |
| `... error="kubernetes discovery: service account token unreadable"` | The token is not mounted. Set `automountServiceAccountToken: true` and `serviceAccountName` (raw manifests) or `discovery.kubernetes.enabled: true` (Helm). |
| `discovery provider failed ... error="kubernetes discovery: API server unreachable"` | Egress to the API server is blocked. Allow it in the NetworkPolicy. |
| `discovery provider failed ... error="kubernetes discovery: HTTP 401 (token rejected)"` | The API server rejects the service account token. Check `automountServiceAccountToken` and the pod's ServiceAccount. |
| `discovery provider failed ... error="kubernetes discovery: API server answered HTTP 503"` | The API server is overloaded or restarting (also `429`, other `5xx`). The last good tiles stay; it recovers on its own. |
| `discovery provider failed ... error="kubernetes discovery: response too large"` | Too many objects in one answer. Limit `kubernetes.namespaces` or `kinds`. |
| `discovery skipped object provider=kubernetes object="ingressroute (all)" error="kind ingressroute: CRD not installed"` | The Traefik CRDs are missing. Harmless; remove `ingressroute` from `kubernetes.kinds` to silence it. |
| `... error="kind ingress: forbidden (apply deploy/kubernetes/discovery-rbac.yaml)"` | The service account may not `list` that kind. Apply the RBAC file, or the namespaced Roles for every namespace in `kubernetes.namespaces`. |
| `discovery provider failed ... error="docker discovery: cannot reach unix:///var/run/docker.sock ..."` | The socket is not mounted, or the proxy address is wrong (`tcp://` endpoints: check the host name and port). Hint `permission denied`: the ezDash user may not read the socket. Use a socket proxy. |
| `... error="docker discovery: ... answered HTTP 403"` | The socket proxy denies the container list. Set `CONTAINERS=1` on it. |
| `... error="docker discovery: response too large"` | Very many containers on that host. Put a filtering proxy in front. |
| `discovery skipped object provider=docker object="container web" key=ezdash.order error="must be an integer"` | The label value is invalid. Fix it on the container. |
| `... key=ezdash.titel error="unknown key"` | A misspelled key. The valid keys are in the table above. |
| `... key=ezdash.check error="must be http, none, http(s)://... or tcp://host:port"` | Fix the check value. `http` also needs an href. |
| `discovery: container web: skipped: duplicate id "x" (used by ...)` | Two objects claim the same id. Set a unique `ezdash.id` on one. |
| `discovery: ingress media/x: skipped: namespace "x" is not in discovery.kubernetes.namespaces` | The object lives outside the configured namespaces. |
| `discovery: ingress media/x: skipped: param "api_key": secret EZDASH_SECRET_X is not in discovery.secrets.allow` | List the secret under `discovery.secrets.allow` with the hosts it may go to. |
| `discovery: ingress media/x: skipped: secret EZDASH_SECRET_X may not be sent to host:port (not in its discovery.secrets.allow hosts)` | The tile's URL host is not allowed for that secret. A host entry with a port needs that exact port in the URL. |
| `discovery: ingress media/x: skipped: param "api_key": secret EZDASH_SECRET_X is not allowed for ...` | The object's namespace (or provider) is not in the entry's `namespaces`. |
| `discovery: ingress media/x: skipped: template "x": unknown template ...` or a missing param | The same errors as in `dashboard.yaml`; see [Widget templates](widget-templates.md#errors). |
| `discovery provider recovered provider=docker` | info: the provider works again after a failure. |
| `health poll failed provider=kubernetes err="kubernetes health: listing endpointslices: forbidden"` | Tiles with platform health show `health unavailable`. Allow `list` on `endpointslices` (the RBAC file does). |
| `health poll failed provider=docker ...` | Same causes as `discovery provider failed`; tiles show `docker: health unavailable`. |
| `health poll recovered provider=docker` | info: health is read again. |

A tile that does not appear and has no log line: check `ezdash.enable` is the
string `"true"` (quote it in YAML), that the prefix is right (`ezdash.` for
Docker, `ezdash.io/` for Kubernetes), and that a tile of `dashboard.yaml` does
not already use the id (the panel shows it as overridden).
