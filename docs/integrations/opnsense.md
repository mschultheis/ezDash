# OPNsense

Template: `opnsense` · [All integrations](index.md)

Shows the status of the first gateway, the number of firewall states, the
memory in use and the bytes received on the WAN interface since boot (a `list`
tile).

- Params: `url` (required), `key` (required, secret), `secret` (required,
  secret), `wan` (logical interface name, default `wan`), `title`.
- API key: System, Access, Users, edit the user, "API keys" adds a key and
  downloads a file with `key` and `secret`. Create a dedicated user without
  login rights and grant it only the read privileges the requests below need
  (Diagnostics and Status pages). The key is sent as the user name and the
  secret as the password of HTTP basic authentication.
- Requests (all `GET`): `/api/routes/gateway/status` (`items[0].status_translated`),
  `/api/diagnostics/firewall/pf_states` (`current`),
  `/api/diagnostics/system/system_resources` (`memory.used`) and
  `/api/diagnostics/traffic/interface` (`interfaces.<wan>["bytes received"]`).
- Throughput needs a rate and the traffic endpoint only returns counters, so the
  tile shows the received total; use a Prometheus exporter and a `timeseries`
  tile for a rate.
- Certificate: OPNsense uses a self-signed certificate by default; install a
  trusted one, or use an `http` source in `sources.yaml` with `insecure_tls`.
- Verification: `source`. Response shapes come from the OPNsense core source
  (`Routes`, `Diagnostics` API controllers and the `gateway_status.php` and
  `traffic_stats.php` scripts), paths and basic-auth scheme from
  https://docs.opnsense.org/development/api.html, checked 2026-12-10. Which
  exact privileges each call needs is not documented; the 403 hint says so.

```yaml
- template: opnsense
  params:
    url: https://opnsense.home.example
    key: ${EZDASH_SECRET_OPN_KEY}
    secret: ${EZDASH_SECRET_OPN_SECRET}
```
