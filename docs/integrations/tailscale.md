# Tailscale

Template: `tailscale` · [All integrations](index.md)

Number of devices, devices connected to the control server, and devices with an
update available (a `stat` tile).

- Params: `url` (required, use `https://api.tailscale.com`), `token`
  (required, secret), `tailnet` (default `-`, the token's default tailnet),
  `title`.
- Token: an API access token (Settings, Keys) or an access token of an OAuth
  client with only the scope `devices:core:read`; sent as
  `Authorization: Bearer`. API access tokens have no scopes: they carry the
  rights of the user who created them and expire after 1 to 90 days. The
  OAuth scope is the least privilege, but an OAuth access token itself is
  valid for one hour only and ezDash cannot renew it, so in practice use an
  API access token.
- Request: `GET /api/v2/tailnet/<tailnet>/devices`; `Online` counts
  `connectedToControl == true`, `Updates` counts `updateAvailable == true`.
- Both fields are in the default field set of the device list (no
  `fields=all` needed); `updateAvailable` is empty for devices shared in from
  another tailnet.
- Source: Tailscale API OpenAPI (`/openapi/api_tailscale_api_v2`), checked
  2026-12-08 and again 2026-12-11.
- Verification: `docs` (`meta.verified`); see Source above.

```yaml
- template: tailscale
  params:
    url: https://api.tailscale.com
    token: ${EZDASH_SECRET_TAILSCALE}
```
