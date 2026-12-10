# Argo CD

Template: `argocd` · [All integrations](index.md)

Shows the number of applications and how many are `Synced`, `OutOfSync` and
`Degraded` (a `list` tile).

- Params: `url` (required), `token` (required, secret), `title`.
- Token: create a local account with API key capability and only the
  `applications, get, */*, allow` policy (read-only), then generate a token
  (`argocd account generate-token --account <name>`).
- Request: `GET /api/v1/applications?fields=items.status.sync.status,items.status.health.status`
  with `Authorization: Bearer <token>`; the `fields` parameter keeps the
  response small.
- Source of the API facts: Argo CD API docs (https://argo-cd.readthedocs.io/en/stable/developer-guide/api-docs/,
  via Context7 `/websites/argo-cd_readthedocs_io_en_stable`), checked 2026-12-08.
  The docs confirm the endpoint, the Bearer header and the `items` list; the
  `fields` filter and the field names `status.sync.status` / `status.health.status`
  follow the Application resource and are not spelled out on that page.
- Verification: `docs` (`meta.verified`); see Source above.

```yaml
- template: argocd
  params:
    url: https://argocd.example.com
    token: ${EZDASH_SECRET_ARGOCD}
```
