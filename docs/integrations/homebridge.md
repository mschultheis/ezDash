# Homebridge

Template: `homebridge` · [All integrations](index.md)

Shows the Homebridge status, the CPU load of its host, the number of plugins
with an update and the child bridges that are not running, from the API of the
Homebridge UI (homebridge-config-ui-x) (a `list` tile). A plugin update turns
to warning, a child bridge that is down red.

- Params: `url` (required, the Homebridge UI, port 8581 by default), `user`
  (required), `password` (required, secret), `title`. The user name is put into
  the login body as it is: it must not contain `"` or `\`.
- Login: ezDash logs in with `POST /api/auth/login` (`username`, `password`)
  and sends the returned `access_token` as `Authorization: Bearer <token>`
  (the `login` block with `send_as.prefix`, see
  [Session login](../sources/http.md#session-login)). The token lasts the UI's
  session timeout (8 hours by default); ezDash renews it after 7 hours or when
  Homebridge answers 401.
- User: a **non-admin** user is enough: every endpoint the tile reads only
  needs a valid login. The user must not have two-factor authentication (the
  login cannot send a code). After 10 failed logins Homebridge UI blocks the
  user for 5 minutes; ezDash backs off after a failed login, so a wrong
  password does not hit that limit quickly.
- Requests (all `GET`): `/api/status/homebridge` (`status`: `ok`, `pending` or
  `down`, shown as text), `/api/status/cpu` (`currentLoad`, percent),
  `/api/plugins` (`updateAvailable`, the list includes the UI itself) and
  `/api/status/homebridge/child-bridges` (`status` of each child bridge).
- Uncertain: with server metrics monitoring turned off in the UI settings,
  `currentLoad` is `0`.
- Source: [Homebridge UI API reference](https://github.com/homebridge/homebridge-config-ui-x/wiki/API-Reference)
  (Swagger at `/swagger` of your instance), and the source at v5.30.2
  (`src/core/auth/`, `src/modules/status/`, `src/modules/plugins/`,
  `src/modules/child-bridges/`), read 2026-12-11.
- Verification: `source` (`meta.verified`): written from the documentation and
  the source code and tested against fixtures shaped like the answers the code
  produces; not yet run against a live service. Reports from real
  installations are welcome.

```yaml
- template: homebridge
  params:
    url: http://homebridge.home.example:8581
    user: dashboard
    password: ${EZDASH_SECRET_HOMEBRIDGE}
```
