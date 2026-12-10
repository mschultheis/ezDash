# Network interface (Zabbix)

Template: `interfaces-zabbix` · [All integrations](index.md) · [Family `interfaces`](index.md#monitoring-families)

Family `interfaces`, backend `zabbix`. Link state, traffic and input errors of one network interface of a host monitored by Zabbix (a `list` tile with sparkline).

- Params: `url` (required), `token` (required, secret API token), `host` (required, technical host name), `interface` (required, the discovered name, e.g. `eth0`), `title`.
- Needs the template "Linux by Zabbix agent" (network interface discovery). Items are read through the [`zabbix` source](../sources/zabbix.md); the token needs read access to the host group.
- The link state item must be numeric; the template maps `operstate` to the `ifOperStatus` numbers (1 = up). If your Zabbix version keeps it as text, the tile shows an error for that value only.
- Queries (sent as they are; `$timeFilter` and `$interval` are filled by ezDash):
  - `<host>:vfs.file.contents["/sys/class/net/<interface>/operstate"]`
  - `<host>:net.if.in["<interface>"]`
  - `<host>:net.if.out["<interface>"]`
  - `<host>:net.if.in["<interface>",errors]`
- Sparkline: the tile has `sparkline: true`, so the same queries run as range
  queries for the graph (no separate `series`).
- Verification: `docs`. Item keys come from the Zabbix "Linux by Zabbix agent" template; the link state key is the least certain one. Checked 2026-12-10. The tests serve fixtures and
  compare the exact queries sent, including one range query; no live server was
  queried.

```yaml
- template: interfaces-zabbix
  params:
    url: https://zabbix.home.example
    token: ${EZDASH_SECRET_ZABBIX}
    host: server01
    interface: eth0
```
