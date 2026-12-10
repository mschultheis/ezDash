# Seerr (Jellyseerr, Overseerr)

Template: `seerr` · [All integrations](index.md)

Shows pending and processing media requests, open issues and the version of
Seerr (a `list` tile). Jellyseerr and Overseerr merged into
[Seerr](https://docs.seerr.dev/blog/seerr-release) in 2026; the template works
with all three, because the endpoints it reads have the same fields in the
Seerr and Overseerr API specs.

- Params: `url` (required, usually port 5055), `api_key` (required, secret),
  `title`.
- Authentication: the `X-Api-Key` header with the key from Settings, General.
  The key acts as the original administrator account; Seerr has no read-only
  key, so keep it in a secret. A wrong key is answered with `403`.
- Requests (all `GET`): `/api/v1/request/count` (`pending`, `processing`),
  `/api/v1/issue/count` (`open`) and `/api/v1/status` (`version`, public).
  Pending requests and open issues turn to warning at 1.
- Source: [Seerr API spec](https://github.com/seerr-team/seerr/blob/develop/seerr-api.yml)
  and [Overseerr API spec](https://github.com/sct/overseerr/blob/develop/overseerr-api.yml),
  read from the repositories, 2026-12-11. The 403 answer and the
  administrator role of the key come from Seerr's source
  (`server/middleware/auth.ts`), not the spec.
- Verification: `docs` (`meta.verified`): written from the documentation only and
  tested against fixtures shaped like the documented answers; not yet run
  against a live service. Reports from real installations are welcome.

```yaml
- template: seerr
  params:
    url: http://seerr.home.example:5055
    api_key: ${EZDASH_SECRET_SEERR}
```
