# `http` source

Fetches a JSON document over HTTP and selects values from it with the [JSON path language](jsonpath.md).

```yaml
sources:
  - name: argocd
    type: http
    url: https://argocd.example.lan/api/v1
    headers:
      Authorization: "Bearer ${EZDASH_SECRET_ARGOCD}"
    timeout: 5s
    method: POST            # optional, default GET
    body: '{"k":"v"}'       # optional; sent with Content-Type: application/json
    insecure_tls: false     # optional; skips certificate verification
```

`url`, header values and `body` may contain `${EZDASH_SECRET_<NAME>}` references.

## Basic authentication

```yaml
sources:
  opn:
    type: http
    url: https://opnsense.example.lan
    basic_auth:
      user: ${EZDASH_SECRET_OPN_KEY}
      password: ${EZDASH_SECRET_OPN_SECRET}
```

`basic_auth` sends an `Authorization: Basic ...` header. `user` and `password` may be literals or secret references. `user` may be empty (for example Uptime Kuma takes the API key as the password); at least one of the two must be set. both values are redacted from errors and logs. It is allowed only on `type: http` and cannot be combined with an `Authorization` header (any case). In a [widget template](../widget-templates.md) the same block works with params, and secret params in it follow [Where secrets may go](../widget-templates.md#where-secrets-may-go).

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
