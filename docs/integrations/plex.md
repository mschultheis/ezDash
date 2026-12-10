# Plex

Template: `plex` · [All integrations](index.md)

Shows the number of active streams, the number of libraries, the item count of
one library and the server version of a Plex Media Server (a `list` tile).

- Params: `url` (required, usually with port 32400), `token` (required,
  secret), `section` (library key whose item count is shown, default `1`),
  `title`.
- Authentication: the `X-Plex-Token` header. Plex has no read-only token: use
  the token of an account that can see the libraries, and keep it in a secret.
  The template also sends `Accept: application/json` because Plex answers in
  XML by default.
- Requests (all `GET`): `/status/sessions` (`MediaContainer.size`),
  `/library/sections` (`MediaContainer.size`, the number of libraries; the
  `Directory` entries each have a `key`), `/library/sections/<section>/all?X-Plex-Container-Start=0&X-Plex-Container-Size=0`
  (`MediaContainer.totalSize`, no items are transferred) and `/identity`
  (`MediaContainer.version`).
- Verification: `docs`. Header, JSON negotiation and `size`/`totalSize` follow
  the Plex Media Server API documentation (https://developer.plex.tv/pms/); the
  shapes of the session, section and identity answers are the ones the Homepage
  project's Plex widget and common clients rely on, checked 2026-12-10. The
  fixtures are written from those sources, not from a server.

```yaml
- template: plex
  params:
    url: http://plex.home.example:32400
    token: ${EZDASH_SECRET_PLEX}
    section: "2"
```
