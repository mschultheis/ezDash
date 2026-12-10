# Radarr

Template: `radarr` · [All integrations](index.md)

Shows the download queue length, the number of missing movies, the number of
movies and the number of health issues of Radarr (a `list` tile).

- Params: `url` (required, usually port 7878, include the URL Base if you set
  one), `api_key` (required, secret), `title`.
- Authentication: the `X-Api-Key` header with the key from Settings, General,
  Security. Radarr has a single API key with full rights and no read-only key
  or user: keep it in a secret. Radarr v3 and later answer under `/api/v3`.
- Requests (all `GET`): `/api/v3/queue?page=1&pageSize=1` and
  `/api/v3/wanted/missing?page=1&pageSize=1` (`totalRecords`; one record is
  transferred), `/api/v3/movie` (the number of entries; the full movie list
  is transferred) and `/api/v3/health` (the number of entries). The health
  value turns to warning at 1.
- Verification: `docs`. Endpoints, header and the shared `/api/v3` paging
  answer (`totalRecords`, as in Sonarr; the Radarr web UI uses the same
  queue and wanted lists) follow the Radarr API documentation
  (https://radarr.video/docs/api/); the Homepage project's Radarr widget
  confirms the `/api/v3/movie` list. Checked 2026-12-10. The fixtures are
  written from those sources, not from a server.

```yaml
- template: radarr
  params:
    url: http://radarr.home.example:7878
    api_key: ${EZDASH_SECRET_RADARR}
```
