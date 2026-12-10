# OpenDTU

Template: `opendtu` · [All integrations](index.md)

Shows the current AC power, the yield today and in total, and how many
inverters are reachable and unreachable (a `list` tile) of an
[OpenDTU](https://github.com/tbnobody/OpenDTU) for Hoymiles inverters.

- Params: `url` (required), `user` (default `admin`), `password` (optional,
  secret), `title`.
- Authentication: OpenDTU has a single account, `admin`, so the password is
  the full admin password. Prefer *Settings, Security, Allow readonly access
  to web API* and leave `password` empty: `/api/livedata/status` is then
  readable without credentials. With the password set ezDash sends it as HTTP
  basic authentication.
- Request (`GET`): `/api/livedata/status`: `total.Power.v` (W),
  `total.YieldDay.v` (Wh), `total.YieldTotal.v` (kWh) and the `reachable` flag
  of each entry of `inverters`. Without an `?inv=<serial>` query OpenDTU
  returns every inverter, but only its summary fields, which is all the tile
  needs.
- Icon: none. dashboard-icons has no OpenDTU icon, so the template has no
  bundled icon; put `opendtu.svg` in `<config>/icons/` to add one.
- Verification: `source`. The response and the authentication come from
  `src/WebApi_ws_live.cpp`, `src/WebApi.cpp` and `webapp/src/types/LiveDataStatus.ts`
  in https://github.com/tbnobody/OpenDTU, checked 2026-12-10. The fixtures are
  written from those sources, not from a device.

```yaml
- template: opendtu
  params:
    url: http://opendtu.home.example
    # password: ${EZDASH_SECRET_OPENDTU}   # only if read-only access is off
```
