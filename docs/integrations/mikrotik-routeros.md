# MikroTik RouterOS

Template: `mikrotik-routeros` · [All integrations](index.md)

Shows version, CPU load, free RAM, uptime and the number of running
interfaces of a RouterOS v7 device, read from its REST API (a `list` tile).
For a Prometheus based view see [MikroTik via mktxp](mikrotik-mktxp.md).

- Params: `url` (required, https), `user` (required), `password` (required,
  secret), `title`.
- User: the REST API uses the console users with HTTP basic authentication.
  Create a group with the policies `read`, `api` and `rest-api` only (System,
  Users, Groups) and a user in that group; optionally restrict it with
  `address=<ezDash host>`.
- Requests (all `GET`): `/rest/system/resource` (`version`, `cpu-load`,
  `free-memory`, `uptime`) and `/rest/interface` (entries with
  `running == "true"`). RouterOS returns every value as a string; ezDash
  reads numeric strings as numbers. Free memory is shown instead of used
  memory because ezDash cannot subtract `free-memory` from `total-memory`.
- Needs RouterOS v7.1 or later and the `www-ssl` service (IP, Services) with a
  certificate; without a certificate the service only offers anonymous
  ciphers and no client connects.
- Certificate: use a certificate ezDash trusts (System, Certificates).
  A source with a secret cannot use `insecure_tls`; for a self-signed
  certificate define an `http` source with `insecure_tls` in `sources.yaml`.
- Verification: `docs`. The endpoint, the authentication and the string
  values follow https://manual.mikrotik.com/docs/developer-guides/rest-api/
  (the manual's own `/rest/system/resource` example), checked 2026-12-10;
  the field names `version`, `uptime`, `cpu-load`, `free-memory` and the
  interface fields are the console property names RouterOS maps to JSON. The
  fixtures are written from those sources, not from a router.

```yaml
- template: mikrotik-routeros
  params:
    url: https://router.home.example
    user: monitor
    password: ${EZDASH_SECRET_ROS_PASSWORD}
```
