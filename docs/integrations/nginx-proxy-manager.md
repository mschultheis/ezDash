# Nginx Proxy Manager

Template: `nginx-proxy-manager` · [All integrations](index.md)

Shows the number of proxy hosts, the proxy hosts whose nginx config failed
(shown as offline in the UI), the version of
[Nginx Proxy Manager](https://nginxproxymanager.com) and whether an update is
available (a `list` tile). The status dot comes from `GET /api/`. An offline
host turns red, an available update to warning.

- Params: `url` (required, the admin UI, port 81 by default), `email`
  (required), `password` (required, secret), `title`. The e-mail address is
  put into the login body as it is: it must not contain `"` or `\`.
- Login: ezDash logs in with `POST /api/tokens` (`identity` is the e-mail
  address, `secret` the password) and sends the returned `token` as
  `Authorization: Bearer <token>` (the `login` block with `send_as.prefix`, see
  [Session login](../sources/http.md#session-login)). The token lasts one day;
  ezDash renews it after 23 hours.
- User: create a **non-admin** user (Users, Add User) with the permissions
  Proxy Hosts **View**, everything else **Hidden**, and item visibility
  **All Items** so the counts cover every host, not only the user's own. The
  user must not have two-factor authentication (2.13.6 and later): the login
  cannot send a code. A wrong e-mail address or password is answered with 400.
- Requests (all `GET`): `/api/reports/hosts` (`proxy`),
  `/api/nginx/proxy-hosts` (`meta.nginx_online == false`: hosts whose last
  nginx config test failed; disabled hosts keep the state of their last
  test) and `/api/version/check` (`current`, `update_available`, public,
  since 2.13.5). Nginx Proxy Manager asks GitHub for the latest release and
  caches the answer for 15 minutes; when GitHub cannot be reached it answers
  `current: null`, and the Version row stays empty.
- Source: the source at v2.17.1 (`backend/routes/tokens.js`,
  `backend/lib/express/jwt.js`, `backend/lib/access/*.json`,
  `backend/internal/report.js`, `backend/internal/nginx.js`,
  `backend/routes/version.js`, `backend/internal/remote-version.js`) and the
  API schema in `backend/schema/`, read 2026-12-11.
- Verification: `source` (`meta.verified`): written from the documentation and
  the source code and tested against fixtures shaped like the answers the code
  produces; not yet run against a live service. Reports from real
  installations are welcome.

```yaml
- template: nginx-proxy-manager
  params:
    url: http://npm.home.example:81
    email: dashboard@home.example
    password: ${EZDASH_SECRET_NPM}
```
