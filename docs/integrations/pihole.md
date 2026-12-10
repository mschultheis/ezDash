# Pi-hole

Template: `pihole` · [All integrations](index.md)

Shows the blocking status, the number of queries and blocked queries, the
blocked share and the size of the blocklist of a Pi-hole (a `list` tile).

- Supported: Pi-hole v6 (the `/api` REST API). Pi-hole v5 (`admin/api.php`) is
  not supported.
- Params: `url` (required), `password` (required, secret), `title`.
- Authentication: a [`login`](../sources/http.md#session-login) session.
  ezDash sends `POST /api/auth` with `{"password": "..."}`, takes
  `$.session.sid` and sends it as the `X-FTL-SID` header; the session is
  renewed every 4 minutes (Pi-hole's default validity is 5) and ended with
  `DELETE /api/auth` when the source is closed, so sessions do not pile up
  against Pi-hole's session limit.
- Account: Pi-hole has a single web interface password. Prefer an app password
  (Settings, Web interface / API, "Configure app password"), which also works
  with 2FA enabled and can be revoked on its own.
- A Pi-hole without a password has no login, so this template does not work
  with it: set an app password (or a web interface password). The login sends
  the password to Pi-hole, so use an `https` URL where Pi-hole is reachable
  over HTTPS; with plain `http` keep ezDash and Pi-hole on a trusted network.
  Characters such as `"` and `\` in the password are escaped correctly in the
  JSON login body.
- Requests (all `GET`): `/api/dns/blocking` (`blocking`) and
  `/api/stats/summary` (`queries.total`, `queries.blocked`,
  `queries.percent_blocked`, `gravity.domains_being_blocked`).
- Verification: `docs`. Fields and the auth flow follow the FTL API
  documentation (https://ftl.pi-hole.net/master/docs/), checked 2026-12-10.
  The fixtures are written from that spec, not from a running Pi-hole.

```yaml
- template: pihole
  params:
    url: http://pihole.home.example
    password: ${EZDASH_SECRET_PIHOLE}
```
