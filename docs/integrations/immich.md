# Immich

Template: `immich` · [All integrations](index.md)

Shows the number of photos and videos and the storage used of an Immich server
(a `list` tile).

- Params: `url` (required, without `/api`), `api_key` (required, secret),
  `title`.
- Authentication: the `x-api-key` header. The statistics endpoint is
  admin-only: create the API key as an administrator (Account Settings, API
  Keys). Recent versions let you limit a key to permissions; the
  `server.statistics` permission is enough. Older keys have the full rights of
  the owner, so keep the key in a secret.
- Requests (all `GET`): `/api/server/statistics` (`photos`, `videos`, `usage`
  in bytes). Servers older than v1.118 used `/api/server-info/statistics`, so
  the template needs a current version.
- Verification: `live` (`meta.verified`), against Immich v3.4.2, with an API key that only has `server.statistics`, 2026-12-10.

```yaml
- template: immich
  params:
    url: http://immich.home.example:2283
    api_key: ${EZDASH_SECRET_IMMICH}
```
