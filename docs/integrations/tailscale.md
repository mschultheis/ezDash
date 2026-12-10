# Tailscale

Template: `tailscale` · [All integrations](index.md)

Number of devices, devices connected to the control server, and devices with an
update available (a `stat` tile).

- Params: `url` (required, use `https://api.tailscale.com`), `token`
  (required, secret), `tailnet` (default `-`, the token's default tailnet),
  `title`.
- Token: an API access token or OAuth access token with scope
  `devices:core:read`; sent as `Authorization: Bearer`.
- Request: `GET /api/v2/tailnet/<tailnet>/devices`; `Online` counts
  `connectedToControl == true`, `Updates` counts `updateAvailable == true`.
- Source: Tailscale API OpenAPI (`/openapi/api_tailscale_api_v2`), checked
  2026-12-08.
- Verification: `docs` (`meta.verified`); see Source above.

```yaml
- template: tailscale
  params:
    url: https://api.tailscale.com
    token: ${EZDASH_SECRET_TAILSCALE}
```
