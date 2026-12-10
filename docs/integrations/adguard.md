# AdGuard Home

Template: `adguard` · [All integrations](index.md)

Shows the protection status, the number of DNS queries and blocked queries and
the average processing time of AdGuard Home (a `list` tile).

- Params: `url` (required, with the port), `user` (required), `password`
  (required, secret), `title`.
- Authentication: HTTP basic authentication with the web interface user.
  Create a separate user in `AdGuardHome.yaml` (`users:`) for ezDash; AdGuard
  Home has no read-only role, so the account can change settings through the
  API. Keep the password in a secret and the instance off the internet.
- Requests (all `GET`): `/control/status` (`protection_enabled`, shown as `1`
  or `0`) and `/control/stats` (`num_dns_queries`, `num_blocked_filtering`,
  `avg_processing_time` in seconds). The API does not return a blocked
  percentage and jsonpath has no arithmetic, so the tile shows counts. The
  statistics cover the interval set in AdGuard Home (24 hours by default).
- Verification: `live` (`meta.verified`), against AdGuard Home v1.0.2, 2026-12-10.

```yaml
- template: adguard
  params:
    url: http://adguard.home.example:3000
    user: ezdash
    password: ${EZDASH_SECRET_ADGUARD}
```
