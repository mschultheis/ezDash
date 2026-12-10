# Host (Glances)

Template: `host-glances` · [All integrations](index.md)

Family `host`, backend `glances`. CPU, RAM and load of a host running the
[Glances](https://nicolargo.github.io/glances/) web server (`glances -w`), from
its REST API (a `stat` tile with sparkline, filled from ezDash's own
history).

- Params: `url` (required, usually port 61208), `token` (optional, secret: the
  Glances password), `user` (default `glances`), `api` (default `5`), `title`.
- Versions: Glances 5.x serves only `/api/5`, Glances 4.x only `/api/4`: set
  `api: "4"` for Glances 4. The three fields keep their names in both.
  Glances 3 (`/api/3`) is not supported.
- Authentication: Glances is open by default. If you set a password
  (`[outputs] password` in Glances 5, `--password` in Glances 4), put it into
  `token`; ezDash sends HTTP basic authentication with `user`. The
  `basic_auth` block always sends the header, also with an empty `token`.
- Requests (all `GET`): `/api/5/cpu` (`total`, percent), `/api/5/mem`
  (`percent`) and `/api/5/load` (`min1`).
- Uncertain: the documentation does not say whether an open Glances (no
  password) ignores the basic authentication header ezDash sends; it should,
  since no route checks credentials then.
- Source: [Glances RESTful API](https://glances.readthedocs.io/en/latest/api/restful.html)
  and `docs/api/restful.rst` at tags v5.0.0 and v4.5.10, read from the
  official docs and repository, 2026-12-11.
- Verification: `docs` (`meta.verified`): written from the documentation only and
  tested against fixtures shaped like the documented answers; not yet run
  against a live service. Reports from real installations are welcome.

```yaml
- template: host-glances
  params:
    url: http://nas.home.example:61208
    # token: ${EZDASH_SECRET_GLANCES}   # only with a Glances password
```
