# Gitea / Forgejo

Template: `gitea` · [All integrations](index.md)

Shows the number of unread notifications of the token's user and the server
version of Gitea or Forgejo (a `list` tile). One template serves both: the
two endpoints have the same schema in both APIs.

- Params: `url` (required, with a sub-path if you serve it under one),
  `token` (required, secret), `title`.
- Token: an access token (Settings, Applications) with only the
  **read:notification** scope. ezDash sends `Authorization: token <token>`,
  the form both APIs document. The notification count is that of the user who
  owns the token; use a dedicated user to watch a bot's or a shared inbox.
  Unread notifications turn to warning at 1.
- Requests (all `GET`): `/api/v1/notifications/new` (`new`) and
  `/api/v1/version` (`version`, public). Forgejo reports its version with the
  Gitea API level it is compatible with, for example `17.0.3+gitea-1.22.0`.
  When Forgejo has `REQUIRE_SIGNIN_VIEW` set, the version needs a token too;
  the tile always sends it.
- Left out: repository, issue and user counts. The APIs return totals only in
  the `X-Total-Count` header, which the `http` source cannot read; `nodeinfo`
  needs federation enabled and is no longer implemented in Gitea 1.27 and
  later.
- Source: [Gitea API usage](https://docs.gitea.com/development/api-usage),
  the [Gitea API spec](https://gitea.com/api/swagger),
  [Forgejo API usage](https://forgejo.org/docs/latest/user/api-usage/) and
  [token scopes](https://forgejo.org/docs/latest/user/authentication/token-scope/),
  and the Forgejo swagger, read from the official docs, 2026-12-11; the
  Forgejo routes and version string checked again in the Forgejo 17.0 source
  (`routers/api/v1/api.go`, `Makefile`), 2026-12-11. That
  `/api/v1/version` needs no token comes from the route setup in the source.
- Verification: `docs` (`meta.verified`): written from the documentation only and
  tested against fixtures shaped like the documented answers; not yet run
  against a live service. Reports from real installations are welcome.

```yaml
- template: gitea
  params:
    url: https://git.home.example
    token: ${EZDASH_SECRET_GITEA}
    title: Forgejo
```
