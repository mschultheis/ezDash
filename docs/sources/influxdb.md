# `influxdb` source

Reads metrics from InfluxDB with **InfluxQL** over the v1-compatible `/query`
endpoint. InfluxDB 1.x, 2.x (with a DBRP mapping) and 3.x all serve it, so one
source type covers all three.

```yaml
sources:
  influx:
    type: influxdb
    url: http://influxdb:8086
    database: telegraf                     # the db parameter, optional
    token: ${EZDASH_SECRET_INFLUX_TOKEN}   # optional, sent as "Authorization: Token ..."
    timeout: 10s                           # optional
```

Instead of `token` you can set `basic_auth` (`user` and `password`, each a
literal or a secret reference) or an [`oauth2`](http.md#oauth2-workload-identity)
block (a bearer token from your identity provider, for an InfluxDB behind an
SSO proxy); only one of the three, and none of them with an `Authorization`
header. The fields `method`,
`body`, `format`, `insecure_tls`, `command`, `args` and `env` are not allowed
for this type.

## Queries

A query is one InfluxQL statement with two Grafana-style macros:

| Macro | Instant query (stat, status, list) | Range query (timeseries, sparkline) |
| --- | --- | --- |
| `$timeFilter` | `time > now() - 10m` | `time >= <start>s AND time <= <end>s` |
| `$interval` | `1m` | the chart step, e.g. `30s` |

```yaml
values:
  - label: CPU
    source: influx
    query: SELECT last("usage_user") FROM "cpu" WHERE "host" = 'nas01' AND $timeFilter
    unit: "%"
series:
  - label: nas01
    source: influx
    query: SELECT mean("usage_idle") FROM "cpu" WHERE "host" = 'nas01' AND $timeFilter GROUP BY time($interval)
```

- An instant query takes the last non-null value of each series.
- Tags become labels, so `GROUP BY "host"` yields one row or series per host
  with the label `host`. If a series has several value columns, each becomes
  its own result with an additional label `field`.
- Only a single `SELECT` or `SHOW` statement is accepted. Anything else, a
  second statement after `;` or `SELECT ... INTO` is rejected when the
  configuration loads (and again before a request is sent), so a template can
  never write or drop data. A `;` inside a quoted string is fine.
- An `error` in the InfluxDB answer is shown as a `server` error with the
  first 120 characters of the message; an answer without any series is
  reported as `no_value`.

## Templates

Template sources accept `database` (only for `influxdb`) next to `url`,
`token`, `basic_auth` and `oauth2`. A secret param may be used in `token`,
`basic_auth` and the `oauth2` credentials under the usual rules for secret
destinations, but not in
`database`. See [Widget templates](../widget-templates.md).
