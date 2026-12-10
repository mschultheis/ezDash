# Sonarr

Template: `sonarr` · [All integrations](index.md)

Shows the download queue length, the number of missing episodes, the number of
series and the number of health issues of Sonarr (a `list` tile).

- Params: `url` (required, usually port 8989, include the URL Base if you set
  one), `api_key` (required, secret), `title`.
- Authentication: the `X-Api-Key` header with the key from Settings, General,
  Security. Sonarr has a single API key with full rights and no read-only key
  or user: keep it in a secret. Sonarr v3 and v4 both answer under `/api/v3`.
- Requests (all `GET`): `/api/v3/queue?page=1&pageSize=1` and
  `/api/v3/wanted/missing?page=1&pageSize=1` (`totalRecords`; one record is
  transferred), `/api/v3/series` (the number of entries; the full series list
  is transferred) and `/api/v3/health` (the number of entries). The health
  value turns to warning at 1.
- Verification: `docs`. Endpoints, header and paging fields follow the Sonarr
  API documentation (https://sonarr.tv/docs/api/) and the Homepage project's
  Sonarr widget, which validates `totalRecords`; checked 2026-12-10. The
  fixtures are written from those sources, not from a server.

```yaml
- template: sonarr
  params:
    url: http://sonarr.home.example:8989
    api_key: ${EZDASH_SECRET_SONARR}
```
