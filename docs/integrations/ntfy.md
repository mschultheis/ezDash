# ntfy

Template: `ntfy` · [All integrations](index.md)

Shows whether an [ntfy](https://ntfy.sh) server is healthy, the number of
messages published and the current message rate (a `list` tile). Unhealthy
turns red.

- Params: `url` (required, the `base-url`), `title`. No credentials:
  `/v1/health` and `/v1/stats` are public, also with
  `auth-default-access: deny-all`.
- Requests (all `GET`): `/v1/health` (`healthy`) and `/v1/stats`
  (`messages`, the total of published messages kept in the message cache
  database; `messages_rate`, the average messages per second over the last
  minutes). `/v1/stats` exists since ntfy 2.4.
- Left out: per-topic messages (the topic endpoints stream one JSON object per
  line, which the `http` source cannot read), the version (`/v1/version`
  needs an admin user) and the per-user quota of `/v1/account` (ntfy access
  tokens have the full rights of their user).
- Source: [ntfy config: health check and monitoring](https://docs.ntfy.sh/config/#health-check),
  and the source at v2.38.4 (`server/server.go` routes, `server/types.go`
  for `apiHealthResponse` and `apiStatsResponse`), read 2026-12-11.
- Verification: `source` (`meta.verified`): written from the documentation and
  the source code and tested against fixtures shaped like the answers the code
  produces; not yet run against a live service. Reports from real
  installations are welcome.

```yaml
- template: ntfy
  params:
    url: https://ntfy.home.example
```
