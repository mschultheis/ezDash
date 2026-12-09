# `zabbix` source

Reads item history and trends from the Zabbix JSON-RPC API.

```yaml
sources:
  zbx:
    type: zabbix
    url: https://zabbix.example.com
    token: ${EZDASH_SECRET_ZABBIX_TOKEN}   # required, only as a secret reference
    timeout: 10s                           # optional
```

Create an API token in Zabbix under *Users → API tokens*. A read-only user
with access to the hosts you want to show is enough. Zabbix 6.4 and newer
take it as a bearer token. Older versions get it in the `auth` field of the
request body; ezDash handles both.

## Queries

A query is `<host>:<item key>`, split at the first `:`. The host is the
technical host name. The key may contain `:` and brackets.

```yaml
values:
  - label: CPU
    source: zbx
    query: nas01:system.cpu.util
    unit: "%"
  - label: eth0 in
    source: zbx
    query: nas01:net.if.in["eth0"]
```

- A `*` in the key searches for several items, for example
  `nas01:net.if.*`. Each match becomes its own series or list row, labelled
  with the item key and name. A wildcard skips non-numeric items. An exact
  key that is not numeric is an error.
- Ranges up to 48 h are read with `history.get`, longer ranges with
  `trend.get`.

The built-in template `zabbix-host` shows CPU and RAM of one host without any
source setup. See [Widget templates](../widget-templates.md).
