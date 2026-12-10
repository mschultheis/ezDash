# Technitium DNS

Template: `technitium` · [All integrations](index.md)

Queries, blocked queries and clients of the last hour (a `stat` tile).

- Params: `url` (required), `token` (required, secret), `title`.
- Token: create an API token for a user with the Dashboard "View" permission.
  It is sent as `Authorization: Bearer <token>` (required since Technitium
  v15; the older `?token=` query form is not used, so the token never shows up
  in URLs or error texts).
- Request: `GET /api/dashboard/stats/get?type=LastHour`, fields
  `response.stats.totalQueries`, `totalBlocked`, `totalClients`.
- Source: Technitium APIDOCS (Context7 `/technitiumsoftware/dnsserver`),
  checked 2026-12-08.
- Verification: `docs` (`meta.verified`); see Source above.

```yaml
- template: technitium
  params:
    url: http://192.0.2.8:5380
    token: ${EZDASH_SECRET_TECHNITIUM}
```
