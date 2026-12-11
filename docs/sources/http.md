# `http` source

Fetches a JSON document over HTTP and selects values from it with the [JSON path language](jsonpath.md).

```yaml
sources:
  - name: argocd
    type: http
    url: https://argocd.home.example/api/v1
    headers:
      Authorization: "Bearer ${EZDASH_SECRET_ARGOCD}"
    timeout: 5s
    method: POST            # optional, default GET
    body: '{"k":"v"}'       # optional; sent with Content-Type: application/json
    insecure_tls: false     # optional; skips certificate verification
    format: json            # optional: json (default) or prometheus
```

`url`, header values and `body` may contain `${EZDASH_SECRET_<NAME>}` references. In a JSON body they are inserted JSON-escaped; in a form body URL-encoded.

## Prometheus text format

With `format: prometheus` the answer is read as the Prometheus text exposition format (many services expose `/metrics`, for example Uptime Kuma) and the request asks for `Accept: text/plain`. Each metric becomes a list of samples, `{"labels": {...}, "value": 1}`; comments, `HELP`/`TYPE` lines and timestamps are ignored, and `NaN` or infinite values become null. Queries use the normal [JSON path language](jsonpath.md):

```yaml
sources:
  - name: kuma
    type: http
    url: https://kuma.home.example/metrics
    format: prometheus
    basic_auth:
      password: ${EZDASH_SECRET_KUMA_KEY}
```

```
$.monitor_status[?(@.value == 1)] | count
$.monitor_status[?(@.labels.monitor_name == "web")].value
```

`format` is allowed only on `type: http` (also in widget templates).

## Basic authentication

```yaml
sources:
  opn:
    type: http
    url: https://opnsense.home.example
    basic_auth:
      user: ${EZDASH_SECRET_OPN_KEY}
      password: ${EZDASH_SECRET_OPN_SECRET}
```

`basic_auth` sends an `Authorization: Basic ...` header. `user` and `password` may be literals or secret references. `user` may be empty (for example Uptime Kuma takes the API key as the password); at least one of the two must be set. Both values are redacted from errors and logs. It is allowed on `type: http` and `type: influxdb` (see [InfluxDB](influxdb.md)) and cannot be combined with an `Authorization` header (any case). In a [widget template](../widget-templates.md) the same block works with params, and secret params in it follow [Where secrets may go](../widget-templates.md#where-secrets-may-go).

## Session login

Some services exchange a password for a session id (Pi-hole v6, Synology DSM). The `login` block does that step:

```yaml
sources:
  pihole:
    type: http
    url: https://pihole.home.example
    login:
      path: /api/auth                       # appended to url, like query paths
      method: POST                          # GET or POST, default POST
      body: '{"password":"${EZDASH_SECRET_PIHOLE}"}'   # optional
      headers: { Content-Type: application/json }      # optional
      session: "$.session.sid"              # JSON path of the session id in the answer
      send_as: { header: X-FTL-SID }        # or { query: _sid }
      ttl: 20m                              # optional
      logout: { path: /api/auth, method: DELETE }      # optional
```

- ezDash logs in before the first query and again when the session is missing, older than `ttl`, or a query answers HTTP 401 with a session that has worked before (it expired). Then it logs in once and retries the query once; a second 401 is the error shown on the tile. A session that gets a 401 before any query worked with it is not replaced right away: the 401 is shown and the next login waits like a failed login (below).
- HTTP 403 is reported as `forbidden` for that query only; the session is kept and other queries of the source are not affected. For a service that signals an expired session with 403, set `ttl` so the session is renewed before it expires.
- Concurrent queries of one source share one login. A failed login (an answer that is not 2xx, not JSON or has no session id) is not repeated for 30 seconds, doubling up to 10 minutes, so a wrong password does not lock the account; until then queries show the last login error (class `login`). A service that cannot be reached is tried again on the next poll.
- `path` is a path, not a URL: it must start with `/` and is appended to the path of `url`, so the login always goes to the source's own scheme and host. A body sets `Content-Type: application/json` unless `headers` says otherwise; the source's own `headers` and `basic_auth` are sent too.
- `session` must select a single string value. `send_as` sets exactly one of `header` (header name) or `query` (query parameter added to every query). With `header`, `prefix` goes before the session id in the header value: `send_as: { header: Authorization, prefix: "Bearer " }` sends `Authorization: Bearer <session id>`, for services whose login returns a bearer token (Homebridge, Nginx Proxy Manager). `prefix` is a literal: no secret references, no line breaks.
- Secret references may appear in `body`, `headers` values and the query part of `path` (after `?`, e.g. Synology DSM: `path: "/webapi/auth.cgi?api=SYNO.API.Auth&version=6&method=login&account=me&passwd=${EZDASH_SECRET_DSM}&format=sid"`). In the query they are inserted URL-encoded. They are not allowed in the path before `?` or in `logout`. In a JSON body (the default) they are inserted JSON-escaped; in a form body (`Content-Type: application/x-www-form-urlencoded`) URL-encoded; other content types get the raw value.
- The session id is kept in memory only. It is never logged or stored and is redacted from errors and values like a secret.
- With `logout` (method `GET`, `POST` or `DELETE`, default `POST`), ezDash ends every session it stops using: a session rejected with 401 or expired by `ttl`, and the current one when the source is torn down on a config reload or at shutdown (best effort, 2 second timeout), so services with a session limit (Pi-hole) do not fill up.
- `login` is allowed only on `type: http`. In a [widget template](../widget-templates.md) the same block works with params; secret params in it follow [Where secrets may go](../widget-templates.md#where-secrets-may-go).

## Queries

A query is `[<path>] <expression>`.

- Without a path the source URL itself is fetched.
- If the query starts with `/`, everything up to the first space is a path (it may include `?query`) that is appended to the path of the source URL. Example: with `url: https://host/api`, the query `/v1/apps?all=1 $.items[*].name` requests `https://host/api/v1/apps?all=1`.
- The path is taken as already escaped (`%2F` stays `%2F`). It can never change the host: `//evil.com/x` and `/@evil.com` are plain paths below the source URL. `..` segments are resolved by the server or normalised on the same host and may climb out of the source's base path, but never to another host.
- The rest is a JSON path expression.

Fetches are shared per path: several queries against one path within about two seconds cost a single request.

## Values

| JSON value | Result |
| --- | --- |
| number | the value |
| `true` / `false` | `1` / `0` |
| numeric string (`"7"`) | the number |
| other string | no value; the string is the text of the match |
| `null` | no value |
| object / array | error `value at <expression> is not a scalar` |

A path with no matches yields no samples (not an error).

## Errors

Errors never contain the response body or secret values: `HTTP <code>` for non-2xx statuses (redirects are not followed, so a 3xx is reported as such), `http: invalid JSON response`, `http: response too large` (limit 4 MiB), or `http: <short network problem>`.
