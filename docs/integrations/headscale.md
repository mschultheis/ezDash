# Headscale

Template: `headscale` · [All integrations](index.md)

Shows the number of nodes, the nodes online, the number of users and the
version of a [Headscale](https://headscale.net) control server (a `list`
tile).

- Params: `url` (required, the `server_url`), `api_key` (required,
  secret), `title`.
- Versions: written against Headscale 0.29. Nodes and users work in 0.26 and
  later; `/version` exists since 0.27 (on 0.26 the Version row shows a
  `not_found` error).
- API key: create one with `headscale apikeys create` (it expires after 90
  days by default; `--expiration` sets another lifetime). ezDash sends
  `Authorization: Bearer <key>`. Headscale has no scopes or read-only keys:
  every API key can change the whole server, so keep it only in the secret
  and rotate it.
- Requests (all `GET`): `/api/v1/node` (`nodes[*]`, `online`),
  `/api/v1/user` (`users[*]`) and `/version` (`version`, public). The
  API serialises false booleans too, so `online == true` counts exactly the
  connected nodes.
- Left out: expired nodes. There is no expired flag, only the `expiry`
  timestamp, and a filter cannot compare it with the current time.
- Source: [Headscale API docs](https://headscale.net/stable/ref/api/), and the
  source at v0.29.8 (`proto/headscale/v1/*.proto` for the shapes,
  `hscontrol/app.go` for the JSON options and the authentication,
  `hscontrol/handlers.go` for `/version`), read 2026-12-11.
- Verification: `source` (`meta.verified`): written from the documentation and
  the source code and tested against fixtures shaped like the answers the code
  produces; not yet run against a live service. Reports from real
  installations are welcome.

```yaml
- template: headscale
  params:
    url: https://headscale.home.example
    api_key: ${EZDASH_SECRET_HEADSCALE}
```
