# SABnzbd

Template: `sabnzbd` · [All integrations](index.md)

Shows the current download speed, the number of jobs in the queue, the data
left to download and the data downloaded today of SABnzbd (a `list` tile).

- Params: `url` (required, usually port 8080, include a URL base such as
  `/sabnzbd` if you use one), `api_key` (required, secret), `title`.
- Authentication: SABnzbd takes the key only as the `apikey` query
  parameter, so ezDash appends it to every request URL (`?output=json&apikey=...`).
  Error texts and the editor's request list show the path without the query,
  never the key. The **NZB key** only allows adding jobs and cannot read the
  queue: use the full **API key** (Config, General, Security). SABnzbd has no
  read-only key, so keep it in a secret and the instance off the internet.
- Requests (all `GET`): `/api?mode=queue&limit=1` (`queue.kbpersec` in KB/s,
  `queue.noofslots_total`, `queue.mbleft` in MB; `limit=1` keeps the job list
  short) and `/api?mode=server_stats` (`day`, bytes downloaded today).
- Errors: the documentation says a wrong key gives `API Key Incorrect` but not
  the HTTP status or answer shape. If it is a `200` answer without the
  fields, the tile shows a `no_value` error, with a hint to check the key.
- Source: [SABnzbd 5.1 API](https://sabnzbd.org/wiki/configuration/5.1/api),
  read from the official wiki (compared with the 4.5 page), 2026-12-11.
- Verification: `docs` (`meta.verified`): written from the documentation only and
  tested against fixtures shaped like the documented answers; not yet run
  against a live service. Reports from real installations are welcome.

```yaml
- template: sabnzbd
  params:
    url: http://sabnzbd.home.example:8080
    api_key: ${EZDASH_SECRET_SABNZBD}
```
