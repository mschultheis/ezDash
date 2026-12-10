# Prowlarr

Template: `prowlarr` · [All integrations](index.md)

Shows the number of enabled indexers, indexers with a failure status, health
issues and the version of Prowlarr (a `list` tile).

- Params: `url` (required, usually port 9696, include the URL Base if you set
  one), `api_key` (required, secret), `title`.
- Authentication: the `X-Api-Key` header with the key from Settings, General,
  Security. Prowlarr has a single API key with full rights and no read-only
  key: keep it in a secret.
- Requests (all `GET`): `/api/v1/indexer` (entries with `enable: true`),
  `/api/v1/indexerstatus` (the number of entries), `/api/v1/health` (the
  number of entries) and `/api/v1/system/status` (`version`). Failing and
  health issues turn to warning at 1.
- Uncertain: the API spec describes the status entries (`disabledTill`,
  `mostRecentFailure`) but not when Prowlarr removes them; an indexer that
  has recovered may still be counted until it does.
- Source: [Prowlarr OpenAPI spec](https://github.com/Prowlarr/Prowlarr/blob/develop/src/Prowlarr.Api.V1/openapi.json)
  (rendered at [prowlarr.com/docs/api](https://prowlarr.com/docs/api/)), read
  from the repository, 2026-12-11. The spec has schemas but no example answers.
- Verification: `docs` (`meta.verified`): written from the documentation only and
  tested against fixtures shaped like the documented answers; not yet run
  against a live service. Reports from real installations are welcome.

```yaml
- template: prowlarr
  params:
    url: http://prowlarr.home.example:9696
    api_key: ${EZDASH_SECRET_PROWLARR}
```
