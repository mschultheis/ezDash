# Traefik

Template: `traefik` · [All integrations](index.md)

Shows the number of HTTP routers and services and how many of them have
errors (a `list` tile). Error counts above zero turn red.

- Params: `url` (required, the API entrypoint, e.g.
  `http://traefik.home.example:8080`), `authorization` (optional, secret),
  `title`.
- Request: `GET /api/overview`; the tile reads `http.routers.total`,
  `http.routers.errors`, `http.services.total` and `http.services.errors`.
  Traefik counts a router or service as an error when its status is
  `disabled`.
- Enable the API with `api.insecure: true` (entrypoint `traefik`, port 8080,
  keep it internal) or by routing `api@internal` through a router.
- Behind basic authentication, set `authorization` to the complete header
  value as a secret, for example `Basic <base64 of user:password>`. Traefik's
  own `basicAuth` middleware is the usual case. Without the param no
  `Authorization` header is sent.
- Verification: `source`. The response structure is taken from Traefik's
  `pkg/api/handler_overview.go` (v3.6), checked 2026-12-10; API docs:
  https://doc.traefik.io/traefik/operations/api/.

```yaml
- template: traefik
  params:
    url: http://traefik.home.example:8080
    authorization: ${EZDASH_SECRET_TRAEFIK}   # optional
```
