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
- The user and file counts are not live: serverinfo updates them in its
  background job (`UpdateStorageStats`), so they lag behind until Nextcloud's
  cron has run. A user created with occ who had not logged in yet was not
  counted in the test.
- Verification: `live` (`meta.verified`), against Nextcloud 35.0.3 with serverinfo 7.0.0, 2026-12-10.

```yaml
- template: nextcloud
  params:
    url: https://cloud.home.example
    token: ${EZDASH_SECRET_NEXTCLOUD}
```
