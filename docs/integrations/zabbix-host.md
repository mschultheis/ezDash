# Host (Zabbix)

Template: `zabbix-host` · [All integrations](index.md)

Family `host`, backend `zabbix`. CPU, RAM and load of a host monitored
by Zabbix with the template "Linux by Zabbix agent" (a `stat` tile with
sparkline).

- Params: `url` (required), `token` (required, secret), `host` (required,
  technical host name), `title`.
- Token: Users, API tokens; use a user with read access to the host group.
- Items: `system.cpu.util`, `vm.memory.utilization` and
  `system.cpu.load[all,avg1]`, read through the
  [`zabbix` source](../sources/zabbix.md).
- Verification: `docs` (Zabbix API manual, https://www.zabbix.com/documentation/current/en/manual/api).

```yaml
- template: zabbix-host
  params:
    url: https://zabbix.home.example
    token: ${EZDASH_SECRET_ZABBIX}
    host: server01
```
