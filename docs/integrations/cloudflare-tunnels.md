# Cloudflare Tunnels (API)

Template: `cloudflare-tunnels` · [All integrations](index.md)

Shows how many Cloudflare Tunnels of an account are healthy, degraded and
down, and the number of tunnels, from the Cloudflare API (a `list` tile).
Degraded turns to warning at 1, down red at 1. Tunnels that never ran
(`inactive`) count only in the total; deleted tunnels are left out. For the
metrics of one connector, see [Cloudflare Tunnel (cloudflared)](cloudflared.md).

- Params: `url` (required, `https://api.cloudflare.com`), `token`
  (required, secret), `account_id` (required: dashboard, Account home,
  Account ID), `title`.
- Token: an API token (not the global API key) with the single account
  permission **Cloudflare One Connector: cloudflared Read**
  (`Cloudflare Tunnel Read` works too), limited to that account. ezDash
  sends `Authorization: Bearer <token>`.
- Request: `GET /client/v4/accounts/<account_id>/cfd_tunnel?is_deleted=false&per_page=1000`
  (`result[*].status`: `healthy`, `degraded`, `down` or `inactive`).
- Uncertain: the HTTP status of a wrong or too weak token is not documented
  (the API reference only defines a 4xx `{"success": false, "errors": [...]}`
  envelope); the template has hints for both 401 and 403.
- Source: [List Cloudflare Tunnels](https://developers.cloudflare.com/api/resources/zero_trust/subresources/tunnels/subresources/cloudflared/methods/list/),
  the [token permissions](https://developers.cloudflare.com/fundamentals/api/reference/permissions/)
  and the OpenAPI schema in `cloudflare/api-schemas`, read 2026-12-11.
- Verification: `docs` (`meta.verified`): written from the documentation only and
  tested against fixtures shaped like the documented answers; not yet run
  against a live service. Reports from real installations are welcome.

```yaml
- template: cloudflare-tunnels
  params:
    url: https://api.cloudflare.com
    token: ${EZDASH_SECRET_CLOUDFLARE}
    account_id: 0123456789abcdef0123456789abcdef
```
