# Tautulli

Template: `tautulli` · [All integrations](index.md)

Shows the number of Plex streams, direct plays and transcodes, and whether
Tautulli is connected to the Plex server, from Tautulli (a `list` tile). The
connection turns red when it is lost.

- Params: `url` (required, usually port 8181, include the HTTP root if set),
  `api_key` (required, secret), `title`.
- Authentication: the `X-Api-Key` header (Tautulli 2.18.0 or later; the key is
  in Settings, Web Interface, with the API enabled). Older versions only take
  the key as a query parameter and are not supported by this template.
  Tautulli has one API key with full rights and no read-only key.
- Requests (all `GET`): `/api/v2?cmd=get_activity`
  (`response.data.stream_count`, a numeric string, `stream_count_direct_play`,
  `stream_count_transcode`) and `/api/v2?cmd=server_status`
  (`response.data.connected`, shown as `1` or `0`). Bandwidth is left out: the
  documentation does not give its unit.
- Uncertain: the reference shows the `server_status` result without the
  `response` envelope; the template assumes it sits in `response.data` like
  every other command, as the general structure of the reference says.
- Source: [Tautulli API Reference](https://docs.tautulli.com/api-reference)
  (also Context7 `/tautulli/tautulli`), 2026-12-11.
- Verification: `docs` (`meta.verified`): written from the documentation only and
  tested against fixtures shaped like the documented answers; not yet run
  against a live service. Reports from real installations are welcome.

```yaml
- template: tautulli
  params:
    url: http://tautulli.home.example:8181
    api_key: ${EZDASH_SECRET_TAUTULLI}
```
