# Nginx Proxy Manager

Template: `nginx-proxy-manager` · [All integrations](index.md)

Shows the version of [Nginx Proxy Manager](https://nginxproxymanager.com) and
whether an update is available (a `list` tile), and gives the tile a status
dot from `GET /api/`. An available update turns to warning.

- Params: `url` (required, the admin UI, port 81 by default), `title`. No
  credentials: both endpoints are public.
- Request: `GET /api/version/check` (`current`, `update_available`),
  available since 2.13.5. Nginx Proxy Manager asks GitHub for the latest
  release and caches the answer for 15 minutes; when GitHub cannot be reached
  it answers `current: null`, and the Version row stays empty.
- Left out: proxy host, certificate and other counts. They need a login
  (`POST /api/tokens`), and Nginx Proxy Manager accepts the token only as
  `Authorization: Bearer <token>`; ezDash's session login sends a session
  as a bare header value or a query parameter, so it cannot be used yet.
- Source: the source at v2.17.1 (`backend/routes/main.js`,
  `backend/routes/version.js`, `backend/internal/remote-version.js`,
  `backend/lib/express/jwt.js`), read 2026-12-11.
- Verification: `source` (`meta.verified`): written from the documentation and
  the source code and tested against fixtures shaped like the answers the code
  produces; not yet run against a live service. Reports from real
  installations are welcome.

```yaml
- template: nginx-proxy-manager
  params:
    url: http://npm.home.example:81
```
