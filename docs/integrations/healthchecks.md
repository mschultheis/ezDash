# Healthchecks

Template: `healthchecks` · [All integrations](index.md)

Shows how many checks of a Healthchecks project are up, down and in their
grace period, and the number of checks (a `list` tile). Down turns red at 1,
grace to warning at 1. Works with healthchecks.io and a self-hosted instance.

- Params: `url` (required, the site root: `https://healthchecks.io` or your
  `SITE_ROOT`), `api_key` (required, secret), `title`.
- Authentication: the `X-Api-Key` header. Use a **read-only API key**
  (Project Settings, API Access): it can only list checks and leaves out ping
  and management URLs. Keys are per project, so one tile shows one project.
- Request: `GET /api/v3/checks/` (`checks[*].status`: `new`, `up`, `grace`,
  `down` or `paused`). New and paused checks count only in the total.
- Source: [Healthchecks Management API](https://healthchecks.io/docs/api/),
  read from the official docs, 2026-12-11.
- Verification: `docs` (`meta.verified`): written from the documentation only and
  tested against fixtures shaped like the documented answers; not yet run
  against a live service. Reports from real installations are welcome.

```yaml
- template: healthchecks
  params:
    url: https://healthchecks.io
    api_key: ${EZDASH_SECRET_HEALTHCHECKS}
```
