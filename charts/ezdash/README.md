# ezDash Helm chart

Installs [ezDash](https://github.com/mschultheis/ezDash), a small self-hosted
dashboard for homelabs, on Kubernetes.

```sh
helm install ezdash oci://ghcr.io/mschultheis/charts/ezdash -n ezdash --create-namespace
kubectl -n ezdash port-forward svc/ezdash 8080:8080   # http://localhost:8080/
```

Without any config, ezDash starts with its commented example configuration.
The chart version equals the ezDash version; `--version 0.2.3` pins both.

## What you get

- One Deployment (single replica, `Recreate`) with a persistent config volume.
- A hardened pod: non-root (uid 65532), read-only root filesystem, all
  capabilities dropped, `RuntimeDefault` seccomp, no service account token.
- Startup, liveness (`/healthz`) and readiness (`/readyz`) probes.
- Optional: Ingress or Gateway API `HTTPRoute`, a separate metrics listener
  with `ServiceMonitor`, a NetworkPolicy, a second volume for the history
  store, config files and themes from values, secrets as variables or files.
- `helm test` checks `/readyz` through the Service.

## Configuration

Put the ezDash files into `config.files`. `config.mode` decides who owns them:

| Mode | Behaviour | Use it when |
| --- | --- | --- |
| `seed` (default) | Copied only when the config volume has no `*.yaml` yet. Afterwards the volume and the built-in editor are the source of truth. | You want a starting point and then edit in the UI. |
| `sync` | Copied on every pod start, overwriting the volume's files. A change to the values rolls the pod. Editor changes are lost at the next restart. | GitOps: the values file is the source of truth. |

```yaml
config:
  mode: sync
  files:
    ezdash.yaml: |
      title: Home
      auth:
        login:
          password_hash: ${EZDASH_SECRET_ADMIN_HASH}
    sources.yaml: |
      sources:
        vm:
          type: prometheus
          url: http://vmsingle.monitoring.svc:8428
    dashboard.yaml: |
      pages:
        - name: Apps
          groups:
            - name: Infrastructure
              tiles:
                - { title: Grafana, widget: link, size: s, href: https://grafana.example.com,
                    check: { http: http://grafana.monitoring.svc:3000/api/health } }
    custom.css: |
      :root { --ez-radius: 12px; }
  themes:
    mytheme: |
      name: mytheme
      # ...
secrets:
  existingSecret: ezdash-secrets   # keys: EZDASH_SECRET_ADMIN_HASH, ...
```

Give all three files `ezdash.yaml`, `sources.yaml` and `dashboard.yaml`
(`sources: {}` if you have none). Without one of them ezDash runs degraded
and `/readyz` stays at 503, so the pod never becomes ready.

Theme files land in `themes/<name>.yaml`. With `config.existingConfigMap` the
files come from your own ConfigMap instead (theme keys named
`theme.<name>.yaml`).

Validate a config before you ship it:

```sh
kubectl -n ezdash exec deploy/ezdash -- /ezdash check
```

## Kubernetes discovery

The chart provides what discovery needs, ezDash's own config switches it on.
Set both:

```yaml
discovery:
  kubernetes:
    enabled: true          # RBAC + ServiceAccount token for the pod
    namespaces: [media]    # optional; empty: cluster-wide ClusterRole
config:
  files:
    ezdash.yaml: |
      discovery:
        kubernetes:
          enabled: true
          namespaces: [media]   # same list as above
```

`discovery.kubernetes.enabled` creates read-only RBAC (`get`, `list` on
Ingresses, Traefik IngressRoutes, Services and EndpointSlices; no secrets,
no `watch`, same as `deploy/kubernetes/discovery-rbac.yaml`) and mounts the
service account token, which stays off otherwise. With `namespaces`, a Role
and RoleBinding is created in each listed namespace (they must exist)
instead of a ClusterRole. Use `discovery.kubernetes.rbac.create: false` to
bring your own RBAC. The chart's NetworkPolicy only restricts ingress, so
the API server stays reachable; if you add your own egress policy, allow the
API server (port 443 or 6443, the address depends on the cluster).

## Secrets

Never put tokens or passwords into `config.files`. Reference them:

- `${EZDASH_SECRET_<NAME>}`: an environment variable from
  `secrets.existingSecret` (keys named `EZDASH_SECRET_<NAME>`), or from
  `secrets.values` (keys are the `<NAME>` part; the chart creates the Secret,
  which puts the values into your values file).
- `${file:/secrets/<key>}`: a key of `secretFiles.existingSecret`, mounted
  read-only at `/secrets`.
- `${file:/secrets/tokens/<name>}`: a projected service account token from
  `secretFiles.serviceAccountTokens`, rotated by the kubelet (keyless OAuth2).

Prefer an existing Secret managed by a secret operator (External Secrets,
1Password, Sealed Secrets, ...).

## Exposing it

```yaml
ingress:
  enabled: true
  className: traefik
  hosts:
    - host: dash.example.com
      paths: [{ path: /, pathType: Prefix }]
  tls:
    - secretName: dash-tls
      hosts: [dash.example.com]
```

or with the Gateway API:

```yaml
httpRoute:
  enabled: true
  parentRefs: [{ name: gateway, namespace: gateway-system }]
  hostnames: [dash.example.com]
```

## Metrics

`metrics.enabled` starts the separate listener (default port 9090) for
`/metrics` and `/healthz`. It is **unauthenticated**: it is never part of the
Ingress or HTTPRoute. Restrict it with `networkPolicy.enabled: true`
(`networkPolicy.metricsFrom`, default: the `monitoring` namespace) and add a
`ServiceMonitor` with `metrics.serviceMonitor.enabled: true`.

## Storage

The config volume holds the config, the editor's version history, the
session key and, by default, the history store behind the graphs. It must be
writable and persistent. `persistence.keep: true` (default) keeps the PVC on
`helm uninstall`. `persistence.data.enabled` moves the history store to a
second volume. `persistence.enabled: false` uses an `emptyDir`: everything
is lost when the pod is replaced.

## Values

| Key | Default | Description |
| --- | --- | --- |
| `image.repository` | `ghcr.io/mschultheis/ezdash` | Image. |
| `image.tag` | chart `appVersion` | Image tag. |
| `image.digest` | `""` | Pin a digest (`sha256:...`); wins over the tag. |
| `config.mode` | `seed` | `seed` or `sync`, see above. |
| `config.files` | `{}` | Config files by name. |
| `config.themes` | `{}` | Theme files by name. |
| `config.existingConfigMap` | `""` | Use your own ConfigMap for the files. |
| `secrets.existingSecret` | `""` | Secret with `EZDASH_SECRET_*` keys, loaded as environment. |
| `secrets.values` | `{}` | Let the chart create that Secret. |
| `secretFiles.existingSecret` | `""` | Secret mounted at `/secrets`. |
| `secretFiles.serviceAccountTokens` | `[]` | Projected service account tokens (`name`, `audience`, optional `expirationSeconds`) at `/secrets/tokens/<name>`, for keyless [OAuth2](https://mschultheis.github.io/ezDash/sources/oauth2/). |
| `persistence.enabled` | `true` | Persistent config volume. |
| `persistence.existingClaim` | `""` | Use an existing PVC. |
| `persistence.storageClass` | `""` | Storage class; `-` for none. |
| `persistence.size` | `1Gi` | Volume size. |
| `persistence.keep` | `true` | Keep PVCs on uninstall. |
| `persistence.data.enabled` | `false` | Separate volume for the history store. |
| `logFormat` | `json` | `json` or `text`. |
| `logLevel` | `info` | `debug`, `info`, `warn` or `error`. |
| `metrics.enabled` | `false` | Separate unauthenticated metrics listener. |
| `metrics.port` | `9090` | Its port. |
| `metrics.serviceMonitor.enabled` | `false` | Create a `ServiceMonitor`. |
| `env`, `envFrom` | `[]` | Extra environment, e.g. `TZ`. |
| `service.type` | `ClusterIP` | Service type. |
| `service.port` | `8080` | Service port. |
| `ingress.enabled` | `false` | Create an Ingress. |
| `httpRoute.enabled` | `false` | Create a Gateway API HTTPRoute. |
| `networkPolicy.enabled` | `false` | Create a NetworkPolicy. |
| `networkPolicy.ingressFrom` | `[]` | Who may reach the web port (empty: everyone). |
| `networkPolicy.metricsFrom` | `monitoring` namespace | Who may scrape the metrics port. |
| `discovery.kubernetes.enabled` | `false` | Create discovery RBAC and mount the service account token. |
| `discovery.kubernetes.namespaces` | `[]` | Namespaced Roles instead of a ClusterRole. |
| `discovery.kubernetes.rbac.create` | `true` | Create the RBAC objects. |
| `serviceAccount.automountServiceAccountToken` | `false` | Forced on by Kubernetes discovery. |
| `resources` | 20m / 48Mi, limit 192Mi | Container resources. |
| `podSecurityContext`, `securityContext` | hardened | See `values.yaml`. |
| `nodeSelector`, `tolerations`, `affinity` | empty | Scheduling. |
| `extraVolumes`, `extraVolumeMounts`, `extraInitContainers`, `extraContainers` | `[]` | Escape hatches. |

All values are documented in [`values.yaml`](values.yaml) and checked
against [`values.schema.json`](values.schema.json): a typo in an enum or an
unknown key fails `helm install`.
