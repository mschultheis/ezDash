# Jellyfin

Template: `jellyfin` · [All integrations](index.md)

Shows the number of active streams and the movie, series and episode counts of
a Jellyfin server (a `list` tile).

- Params: `url` (required, usually with port 8096), `api_key` (required,
  secret), `title`.
- Authentication: an API key (Dashboard, Advanced, API Keys). ezDash sends it
  as `Authorization: MediaBrowser Token="<key>"`, the scheme Jellyfin documents
  for API keys. Older servers also accept the key in the `X-Emby-Token` header
  or the `api_key` query parameter; the template does not use those. API keys
  have the rights of an administrator, so keep the key in a secret.
- Requests (all `GET`): `/Sessions` (the number of sessions with a
  `NowPlayingItem` is the number of active streams) and `/Items/Counts`
  (`MovieCount`, `SeriesCount`, `EpisodeCount`).
- Verification: `live` (`meta.verified`), against Jellyfin 12.4.0, 2026-12-10.

```yaml
- template: jellyfin
  params:
    url: http://jellyfin.home.example:8096
    api_key: ${EZDASH_SECRET_JELLYFIN}
```
