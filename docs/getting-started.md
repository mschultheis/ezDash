# Getting started

ezDash is one binary with the web UI built in. The easiest way to run it is
the container image `ghcr.io/mschultheis/ezdash` (amd64 and arm64).

| Tag | Content |
| --- | --- |
| `latest` | the newest release |
| `0.1.0`, `0.1` | a release, or the newest patch of a minor version |
| `edge` | the newest commit on `main` |
| `sha-<commit>` | one commit on `main` |

The [package page](https://github.com/mschultheis/ezDash/pkgs/container/ezdash)
lists all tags. Binaries for Linux and macOS are attached to each
[release](https://github.com/mschultheis/ezDash/releases).

## Docker

```sh
docker run -d --name ezdash -p 8080:8080 \
  -v ezdash:/config \
  ghcr.io/mschultheis/ezdash:latest
```

Open <http://localhost:8080>.

- **First start.** If `/config` is empty, ezDash copies the config from
  `/seed` when you mount one. Otherwise it writes the commented example from
  [`examples/config`](https://github.com/mschultheis/ezDash/tree/main/examples/config).
- **Live reload.** Edits to the YAML files apply without a restart. If a file
  is invalid, the previous config stays active and the error is logged.
- **Volume ownership.** The container runs as uid 65532. Named volumes work
  as they are. A host bind mount for `/config` must be owned by that uid:
  `sudo chown -R 65532:65532 ./config`.

## Docker Compose

[`deploy/compose.yaml`](https://github.com/mschultheis/ezDash/blob/main/deploy/compose.yaml) is a commented starting
point. It covers the config volume, secrets as environment variables or
files, and the optional metrics listener.

```sh
docker compose -f deploy/compose.yaml up -d
```

## Kubernetes

### Helm (recommended)

The chart is published as an OCI artifact next to the image:

```sh
helm install ezdash oci://ghcr.io/mschultheis/charts/ezdash -n ezdash --create-namespace
```

Ship your config with the release and choose who owns it: `seed` copies it
once into an empty volume (then edit in the UI), `sync` overwrites it on every
start (GitOps):

```yaml
config:
  mode: sync
  files:
    ezdash.yaml: |
      title: Home
    dashboard.yaml: |
      pages: [...]
secrets:
  existingSecret: ezdash-secrets   # keys EZDASH_SECRET_<NAME>
ingress:
  enabled: true
  hosts: [{ host: dash.example.com, paths: [{ path: / }] }]
```

Ingress, Gateway API `HTTPRoute`, metrics with `ServiceMonitor`, a
NetworkPolicy and a separate history volume are switches in the values. See
the [chart README](https://github.com/mschultheis/ezDash/tree/main/charts/ezdash)
for all options.

### kustomize

[`deploy/kubernetes`](https://github.com/mschultheis/ezDash/tree/main/deploy/kubernetes) is a kustomize base with these
parts:
- Deployment, Service and PVC;
- a hardened security context and probes;
- an example NetworkPolicy and ServiceMonitor (both optional).

```sh
kubectl kustomize deploy/kubernetes     # inspect
kubectl apply -k deploy/kubernetes
```

The Deployment references a Secret named `ezdash-secrets` for the
`EZDASH_SECRET_*` variables. Create it yourself, for example with a secret
operator. The config PVC is ReadWriteOnce, so the Deployment runs one replica
with the `Recreate` strategy. To ship a config with the deployment, mount a
ConfigMap at `/seed`. It is copied only into an empty config volume.

## From source

```sh
just build                 # builds web/dist and ./ezdash
EZDASH_CONFIG_DIR=./config ./ezdash
```

Requires Go 1.27, Node 26 and [just](https://github.com/casey/just). See
[Development](development.md).

## Next steps

1. Add your data sources in `sources.yaml`. See
   [Configuration](configuration.md#sourcesyaml) and the
   [source pages](overview.md#data).
2. Build pages and tiles in `dashboard.yaml`, or use a
   [widget template](widget-templates.md) for a common service.
3. Validate before you deploy:

   ```sh
   ezdash check -config ./config
   ```

   Add `-allow-missing-secrets` on a machine where the `EZDASH_SECRET_*`
   variables are not set.
4. Decide on sign-in. See [Authentication and editor](auth-and-editor.md).
   Without it, the dashboard is view-only and open to everyone who can reach
   it.
