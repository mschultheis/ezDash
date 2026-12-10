# Network interface (Zabbix)

Template: `interfaces-zabbix` · [All integrations](index.md) · [Family `interfaces`](index.md#monitoring-families)

Family `interfaces`, backend `zabbix`. Link state, traffic and input errors of one network interface of a host monitored by Zabbix (a `list` tile with sparkline).

- Params: `url` (required), `token` (required, secret API token), `host` (required, technical host name), `interface` (required, the discovered name, e.g. `eth0`), `title`.
- Needs the template "Linux by Zabbix agent" (network interface discovery). Items are read through the [`zabbix` source](../sources/zabbix.md); the token needs read access to the host group.
- Link is the `operstate` item, which the template preprocesses to numbers (unknown 0, notpresent 1, down 2, lowerlayerdown 3, testing 4, dormant 5, up 6, as in the Zabbix 7.0 template). The value turns red when it is below 6 (`below: true`, `crit: 6`). Zabbix before 6.0 or a custom template may keep it as text; the tile then shows an error for that value only.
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
