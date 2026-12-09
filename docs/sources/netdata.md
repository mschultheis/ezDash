# `netdata` source

Reads charts from the Netdata v1 data API (`/api/v1/data`) of a Netdata agent
or parent.

```yaml
sources:
  nd:
    type: netdata
    url: http://nas:19999
    token: ${EZDASH_SECRET_NETDATA_TOKEN}  # optional, sent as a bearer token
```

## Queries

A query is a chart, optionally with dimensions:

| Query | Meaning |
| --- | --- |
| `system.cpu` | all dimensions of the chart |
| `system.ram{used}` | one dimension |
| `net.eth0{received,sent}` | several dimensions |

Without `sum(...)`, each dimension becomes its own series or list row,
labelled with the dimension name.

You can wrap a query, each wrapper at most once, and combine wrappers:

- `sum(...)` adds the dimensions; the result is labelled with the chart;
- `abs(...)` takes absolute values (net charts report outgoing traffic as
  negative);
- `pct(...)` gives the selected dimensions as a percentage of all dimensions
  of the chart, for example `pct(system.ram{used})`.

Examples: `pct(system.ram{used})`, `sum(abs(net.eth0))`.

Values keep Netdata's chart units: `system.cpu` is in percent and `net.*` is
in kilobits per second. Set `unit:` to match.

The built-in template `netdata-host` shows CPU, RAM and load of one host. See
[Widget templates](../widget-templates.md).
