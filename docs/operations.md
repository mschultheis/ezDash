# Operations

Install paths: the kustomize base in `deploy/kubernetes`, the compose file
`deploy/compose.yaml` and the Helm chart in `charts/ezdash`.

## Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `EZDASH_CONFIG_DIR` | `/config` | Config directory (`ezdash.yaml`, `sources.yaml`, `dashboard.yaml`). Must be writable and persistent: it also holds the editor's version history (`.history`) and the session key (`.ezdash/session.key`). |
| `EZDASH_SEED_DIR` | `/seed` | Seed config, copied only when the config directory is empty. |
| `EZDASH_DATA_DIR` | `<config dir>/.data` | History store (`history.ezh`). Set it to put the history on its own volume. |
| `EZDASH_LISTEN` | `:8080` | Address of the main listener. |
| `EZDASH_METRICS_LISTEN` | unset | Address of the separate metrics listener, e.g. `:9090`. Unset means no extra listener. An invalid or already occupied address makes the start fail. |
| `EZDASH_LOG_FORMAT` | `text` | `text` or `json`. Any other value stops the start. |
| `EZDASH_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. Any other value stops the start. |
| `EZDASH_SCRIPT_FORMAT` | `1` | Not a setting: ezDash sets it in the environment of `script` sources (the output format version they must produce). It cannot be overridden in a source's `env`. |

Secrets are passed as `EZDASH_SECRET_<NAME>` variables and referenced in YAML
as `${EZDASH_SECRET_<NAME>}`; see the README.

## Metrics

`ezdash.yaml`:

```yaml
metrics:
  enabled: true   # default; false makes /metrics answer 404 everywhere
  public: false   # default
```

`/metrics` is reachable in two ways:

- **Main port** (`EZDASH_LISTEN`). With `public: true` no login is needed.
  Otherwise, once a sign-in method is configured, a logged-in user is
  required (401 otherwise). With `auth.public_view: true` anonymous viewers
  count as logged in, so `/metrics` is then readable anonymously. Without any
  sign-in method it is open, like the rest of the dashboard.
- **Separate listener** (`EZDASH_METRICS_LISTEN`). It serves only `/metrics`
  and `/healthz` and is **unauthenticated**. Do not expose it publicly: keep
  it out of every Ingress/IngressRoute and restrict it with a NetworkPolicy to
  your scraper. `metrics.enabled: false` still applies (404). The compose file
  leaves it commented out for that reason.

The Kubernetes base exposes the listener as container and Service port
`metrics` (9090). `deploy/kubernetes/servicemonitor.yaml` is an optional
`ServiceMonitor` (not in `kustomization.yaml`; uncomment the include line).
The VictoriaMetrics operator converts it.
`deploy/kubernetes/networkpolicy.yaml` is an optional example NetworkPolicy
(also not in `kustomization.yaml`): it allows port 9090 only from the
`monitoring` namespace and port 8080 from anywhere. It needs a CNI that
enforces NetworkPolicy.

| Metric | Type | Labels |
| --- | --- | --- |
| `ezdash_source_query_duration_seconds` | histogram | `source`, `kind` |
| `ezdash_source_query_errors_total` | counter | `source`, `kind` |
| `ezdash_source_errors_total` | counter | `class` (`unreachable`, `tls`, `redirect`, `auth`, `forbidden`, `login`, `not_found`, `format`, `no_value`, `server`) |
| `ezdash_script_run_duration_seconds` | histogram | `source` |
| `ezdash_script_runs_total` | counter | `source`, `result` (`ok`, `error`, `timeout`) |
| `ezdash_login_failures_total` | counter | `reason` (`invalid_credentials`, `kiosk_invalid`, `rate_limited`) |
| `ezdash_config_reloads_total` | counter | `result` (`ok`, `error`) |
| `ezdash_history_series` | gauge | |
| `ezdash_history_points` | gauge | |
| `ezdash_history_file_bytes` | gauge | |
| `ezdash_build_info` | gauge, always 1 | `version`, `goversion` |

`source` is always a configured source name, so cardinality is bounded by the
configuration; series of removed sources are dropped on reload.
`ezdash_source_errors_total` counts a tile entering an error class once, not
once per poll. Discovery has no metrics of its own: use the logs below and
the editor's Discovery panel.

## Logs

Logs go to stderr, as `text` or `json` (`EZDASH_LOG_FORMAT`). Every resolved
secret value is redacted from all log output, including its escaped and quoted
variants, in attribute values as well as attribute keys and group names.

Log lines you will see besides the startup and reload lines:

| Line | Meaning |
| --- | --- |
| `source error tile=... template=... source=... class=... path=... hint=... error=...` | warn, once per change of a tile's error (not per poll). `path` is the query path only, never host or query string. |
| `source recovered tile=...` | info: the tile answers again. |
| `discovery enabled`, `discovery provider=... objects=... tiles=... skipped=...` | info: a discovery provider started and what it found after each change. |
| `discovery provider failed`, `discovery skipped object`, `discovery: <object>: skipped: ...`, `health poll failed` | warn, with `hint`. Causes and fixes: [Discovery troubleshooting](discovery.md#troubleshooting). |
| `discovery provider recovered`, `health poll recovered` | info. |

`configError` in `/api/dashboard` depends on the caller. When authentication is
configured, anonymous callers and kiosk displays get only the fixed message
`configuration invalid – see server log`. Signed-in users get the real error
text with secret values redacted. Without any sign-in method everyone sees the
redacted text.

## Testing integrations

When a tile shows an error, two tools show what happened step by step.
Both run the tile's queries once with fresh sources (no cached answers, no
shared login session; a login session is logged out afterwards), within 15
seconds per tile.

- **Test connection** (editor only): `POST /api/editor/test` with
  `{"tile": {...}}`, the tile as in `dashboard.yaml` (`template` plus
  `params`, or a plain tile). The tile is loaded against the current config
  like the loader does, but nothing is written. The answer lists the steps:
  `login` (status, `session found` or the error), each `request` (method,
  path, status, duration, content type) and each `value` (result or error
  class and message). For `format` and `no_value` errors the request step
  carries the first 2 KB of the answer, redacted, with strings longer than 80
  characters shortened. Paths never include the host or the query string.
  Viewers and kiosks get 403. Each signed-in session (each user with proxy
  auth) may run 10 tests per minute; then the answer is 429 with
  `Retry-After`. Each run logs one info line with the template name and the
  source hosts, never paths or secrets. `GET /api/editor/integrations` lists the built-in and user templates
  with their params and catalog data, plus load errors of broken user
  templates.
- **`ezdash check -probe`**: after the normal check, probes every tile that
  has values or series and prints one block per tile, for example:

  ```
  tile argo (argocd)
    request GET /api/v1/applications 403 12ms forbidden: HTTP 403: token lacks permission
    hint: The token lacks a permission; see the integration's required permissions.
    value Apps forbidden: HTTP 403: token lacks permission
  ```

  The hint is the template's `meta.hints` entry for the class, else the
  default hint. For `format` and `no_value` errors the redacted start of the
  answer follows, each line prefixed with `>`. The exit code is 1 if any step
  failed. `-probe` contacts the services with the real secrets, so it cannot
  be combined with `-allow-missing-secrets`. In a container, run it with the
  same environment as the server, e.g.
  `docker exec <container> /ezdash check -config /config -probe`.

## Client IP and proxies

- `auth.trusted_proxies`: peers whose `X-Forwarded-For` is believed for the
  client IP (login rate limit). Defaults to `auth.proxy.trusted`; an explicit
  `[]` trusts none.
- `auth.proxy.trusted`: only for header (forward-auth) login.

A `/0` prefix (`0.0.0.0/0`, `::/0`) in either list trusts every client and
logs a warning at start and on reload. Details:
[Authentication and editor](auth-and-editor.md).

## Volumes

`/config` must stay writable and persistent (the container root filesystem is
read-only). The history store lives in `/config/.data` unless
`EZDASH_DATA_DIR` points elsewhere; the Kubernetes example has a commented
`ezdash-data` PVC for that. A separate data volume needs all of these together
(uncomment or add them in one change): `EZDASH_DATA_DIR`, the volume, the
volumeMount, and a PVC (copy `pvc.yaml` with the name `ezdash-data`). Missing
one leaves the history on the config volume or the pod unschedulable. See
[History](history.md).
