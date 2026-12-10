# Synology DSM

Template: `synology` · [All integrations](index.md)

Shows the status and used space of a volume, the system temperature and the RAM
usage of a DiskStation (a `list` tile).

- Params: `url` (required, with the port, usually `https://...:5001`), `user`
  (required), `password` (required, secret), `volume` (default `volume_1`),
  `title`.
- Authentication: a [`login`](../sources/http.md#session-login) session. ezDash
  calls `GET /webapi/entry.cgi?api=SYNO.API.Auth&version=6&method=login&account=...&passwd=...&format=sid`,
  takes `$.data.sid` and sends it as `_sid` with every query; the session is
  renewed every 30 minutes and ended with `method=logout` when the source is
  closed.
- DSM's login is a `GET` with the password in the query string, so a reverse
  proxy in front of DSM may log it. Use a dedicated low-privilege account for
  ezDash and never your own.
- Account: use a dedicated account without 2-step verification (it cannot log
  in this way). The system and storage APIs normally need a member of the
  `administrators` group; deny the account every application and all shared
  folders. DSM answers errors with HTTP 200 and `success: false`, so a missing
  permission shows as "matched nothing" (hint: code 105).
- Requests: `SYNO.Core.System` `info` with `type=storage`
  (`data.vol_info[]` with `name`, `status`, `used_size`, `total_size`),
  `SYNO.Core.System` `info` (`data.sys_temp`) and
  `SYNO.Core.System.Utilization` `get` (`data.memory.real_usage`), all
  `version=1`, `GET /webapi/entry.cgi`.
- jsonpath has no arithmetic, so the tile shows the used size, not a percentage.
- Verification: `docs`. The login call follows Synology's Login Web API Guide
  (https://global.download.synology.com/download/Document/Software/DeveloperGuide/Os/DSM/All/enu/DSM_Login_Web_API_Guide_enu.pdf).
  The data calls and field names are not covered by a public Synology
  document; they are taken from the Homepage project's DiskStation widget
  (`src/widgets/diskstation`), checked 2026-12-10. The fixtures are written
  from those sources, not from a NAS.

```yaml
- template: synology
  params:
    url: https://nas.home.example:5001
    user: monitor
    password: ${EZDASH_SECRET_DSM}
```
