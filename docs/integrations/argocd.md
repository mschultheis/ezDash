# Argo CD

Template: `argocd` · [All integrations](index.md)

Shows the number of applications and how many are `Synced`, `OutOfSync` and
`Degraded` (a `list` tile).

- Params: `url` (required), `token` (required, secret), `title`.
- Token: create a local account with API key capability and only the
  `applications, get, */*, allow` policy (read-only), then generate a token
  (`argocd account generate-token --account <name>`).
- Request: `GET /api/v1/applications?fields=items.status.sync.status,items.status.health`
  with `Authorization: Bearer <token>`; the `fields` parameter keeps the
  response small.
- Source of the API facts: Argo CD API docs (https://argo-cd.readthedocs.io/en/stable/developer-guide/api-docs/,
  via Context7 `/websites/argo-cd_readthedocs_io_en_stable`), checked 2026-12-08.
  The docs confirm the endpoint, the Bearer header and the `items` list. The
  `fields` filter must name `items.status.health`, not
  `items.status.health.status`: Argo CD 3.x returns no health for the longer
  path, so every app would count as not degraded.
- Verification: `live` (`meta.verified`), against Argo CD v3.6.3, 2026-12-10.

```yaml
- template: argocd
  params:
    url: https://argocd.example.com
    token: ${EZDASH_SECRET_ARGOCD}
```
