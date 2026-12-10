# authentik

Template: `authentik` · [All integrations](index.md)

Shows the running version, whether an update is available, the number of
connected workers and the number of tasks in error state of authentik (a
`list` tile). No worker turns red, an available update and failed tasks
turn to warning.

- Params: `url` (required), `token` (required, secret), `title`.
- Token: an API token (Directory, Tokens and App passwords, intent **API**) of
  a dedicated service account, sent as `Authorization: Bearer <token>`. The
  version and task status need only an authenticated user; the worker list
  needs the permission **Can view system info**
  (`authentik_rbac.view_system_info`), so give the service account a role
  with only that permission. authentik answers a bad token with `403`.
- Requests (all `GET`): `/api/v3/admin/version/` (`version_current`,
  `outdated` shown as `1` or `0`), `/api/v3/tasks/workers/` (the number of
  entries) and `/api/v3/tasks/tasks/status/` (`error`).
- Versions: written against 2026.11. The worker list moved: `/api/v3/admin/workers/`
  until 2025.6, `/api/v3/tasks/workers` (no slash) from 2025.8 to 2026.2,
  `/api/v3/tasks/workers/` from 2026.5. The task status exists since 2025.8.
  On older versions those two rows fail with `not_found`.
- Left out: failed logins. The events API has no time filter, so the count
  would cover the whole event retention.
- Source: [authentik API docs](https://docs.goauthentik.io/developer-docs/api/)
  and the API schema `schema.yml` at tag `version/2026.11.0` (compared with
  2025.6 to 2026.8), read from the repository, 2026-12-11. The permission per
  endpoint comes from the view source, the schema does not list it.
- Verification: `docs` (`meta.verified`): written from the documentation only and
  tested against fixtures shaped like the documented answers; not yet run
  against a live service. Reports from real installations are welcome.

```yaml
- template: authentik
  params:
    url: https://auth.home.example
    token: ${EZDASH_SECRET_AUTHENTIK}
```
