# Host (Zabbix)

Template: `zabbix-host` · [All integrations](index.md)

Family `host`, backend `zabbix`. CPU, RAM and load of a host monitored
by Zabbix with the template "Linux by Zabbix agent" (a `stat` tile with
sparkline).

- Params: `url` (required), `token` (required, secret), `host` (required,
  technical host name), `memory_key`, `title`.
- `memory_key` defaults to `vm.memory.utilization`, the item of the official
  "Linux by Zabbix agent" template. Hosts with hand-made items often only have
  the agent key `vm.memory.util`; set `memory_key: vm.memory.util` there,
  otherwise RAM stays empty.
- Token: Users, API tokens; use a user with read access to the host group.
- Items: `system.cpu.util`, `vm.memory.utilization` and
  `system.cpu.load[all,avg1]`, read through the
  [`zabbix` source](../sources/zabbix.md).
- Verification: `live` (`meta.verified`), against Zabbix 7.0.32, Linux agents, 2026-12-10.

```yaml
- template: zabbix-host
  params:
    url: https://zabbix.home.example
    token: ${EZDASH_SECRET_ZABBIX}
    host: server01
```
