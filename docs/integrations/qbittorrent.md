# qBittorrent

Template: `qbittorrent` · [All integrations](index.md)

Shows the download and upload speed and the number of downloading and active
torrents of qBittorrent (a `list` tile).

- Params: `url` (required, the Web UI URL, usually port 8080), `api_key`
  (optional, secret), `title`.
- Authentication, two ways:
    - **API key** (WebAPI 2.14.1 or later, i.e. the qBittorrent 5.2 series as
      far as the changelog shows): create it in qBittorrent and set it as
      `api_key`; ezDash sends `Authorization: Bearer <key>`. The API key has
      the full rights of the Web UI user, qBittorrent has no read-only key. A
      wrong key is answered with `401` since WebAPI 2.17 and with `403`
      before.
    - **No key**: leave `api_key` empty and add ezDash's address to "Bypass
      authentication for clients in whitelisted IP subnets" (Web UI options).
      Then no `Authorization` header is sent. Anyone from that subnet can
      control qBittorrent, so keep the subnet narrow.

    The classic cookie login (`/api/v2/auth/login`) is not used: it returns
    the session in a cookie, which the `http` source cannot read.
- Requests (all `GET`): `/api/v2/transfer/info` (`dl_info_speed`,
  `up_info_speed`, bytes per second), `/api/v2/torrents/info?filter=downloading`
  and `/api/v2/torrents/info?filter=active` (the number of entries; the
  matching torrent list is transferred).
- Source: [WebUI API (qBittorrent 5.0)](https://github.com/qbittorrent/qBittorrent/wiki/WebUI-API-(qBittorrent-5.0))
  and the [WebAPI changelog](https://github.com/qbittorrent/qBittorrent/blob/master/WebAPI_Changelog.md)
  (API key, Bearer header, 401 vs 403), read from the official wiki and
  repository, 2026-12-11.
- Verification: `docs` (`meta.verified`): written from the documentation only and
  tested against fixtures shaped like the documented answers; not yet run
  against a live service. Reports from real installations are welcome.

```yaml
- template: qbittorrent
  params:
    url: http://qbittorrent.home.example:8080
    api_key: ${EZDASH_SECRET_QBITTORRENT}
```
