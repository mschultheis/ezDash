# TrueNAS

Template: `truenas` · [All integrations](index.md)

Shows the TrueNAS version, uptime, the number of pools and of unhealthy
pools, and the number of alerts that are not dismissed (a `list` tile). The
unhealthy-pool value turns critical above 0, alerts turn warn above 0.

- Params: `url` (required, https), `api_key` (required, secret), `title`.
- API key: in the web UI create a key for a dedicated user (Credentials,
  Local Users, edit, API Keys; or the API Keys page) and give that user a
  read-only role such as Readonly Admin. The key is sent as
  `Authorization: Bearer <key>`. TrueNAS only accepts API keys over https and
  **revokes a key that was sent over plain http**, so always use an https URL.
- Requests (all `GET`): `/api/v2.0/system/info` (`version`, `uptime_seconds`),
  `/api/v2.0/pool` (count of entries, entries with `healthy == false`) and
  `/api/v2.0/alert/list` (entries with `dismissed == false`).
- **Deprecation**: this template uses the REST API v2.0. TrueNAS deprecated it
  in 25.04 and removes it in 27 (the replacement is the versioned JSON-RPC
  over WebSocket API, which ezDash cannot poll). It works on releases that still
  ship REST (checked against the 25.10 definitions); on a release without it
  the tile reports `not_found` and the hint says why.
- Certificate: TrueNAS ships a self-signed certificate. Install a trusted one,
  because a source that carries a secret may not set `insecure_tls`.
- Verification: `source`. Field names and types come from the TrueNAS
  middleware API definitions (`api/v25_10_5/system.py`, `pool.py`, `alert.py`
  in https://github.com/truenas/middleware), the deprecation notice from
  https://www.truenas.com/docs/api/rest.html, checked 2026-12-10. The
  fixtures are written from those definitions, not from a server.

```yaml
- template: truenas
  params:
    url: https://truenas.home.example
    api_key: ${EZDASH_SECRET_TRUENAS_KEY}
```
