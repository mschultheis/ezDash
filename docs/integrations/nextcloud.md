# Nextcloud

Template: `nextcloud` · [All integrations](index.md)

Shows users, files, shares, users active in the last 24 hours and the version of a
Nextcloud server, read from the `serverinfo` app (a `list` tile).

- Params: `url` (required, include a sub path if Nextcloud lives under one),
  `token` (required, secret), `title`.
- Authentication: the `NC-Token` header with the monitoring token of the
  serverinfo app. Set one with
  `occ config:app:set serverinfo token --value <token>` (or in Administration
  settings, System). That token only opens the serverinfo endpoint, so it is
  the least-privilege choice; there is no need for an admin app password. The
  template also sends `OCS-APIRequest: true`, which the OCS API expects.
- Requests (all `GET`): `/ocs/v2.php/apps/serverinfo/api/v1/info?format=json`
  (`ocs.data.nextcloud.storage.num_users`, `num_files`, `ocs.data.nextcloud.shares.num_shares`,
  `ocs.data.activeUsers.last24hours`, `ocs.data.nextcloud.system.version`).
  The endpoint throttles failed attempts, so a wrong token locks itself out
  for a while.
- Verification: `source`. Header handling is taken from the serverinfo app's
  `ApiController` (token compared with `hash_equals`, admin session as the
  fallback) and the field names from its README and the Homepage project's
  Nextcloud widget, checked 2026-12-10. The fixture is written from those
  sources, not from a server.

```yaml
- template: nextcloud
  params:
    url: https://cloud.home.example
    token: ${EZDASH_SECRET_NEXTCLOUD}
```
