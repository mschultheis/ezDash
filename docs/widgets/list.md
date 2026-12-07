# `list` widget

Shows one row per item: status dot, name, value and, optionally, a sparkline. It suits "many similar things" such as services, apps or disks.

```yaml
- id: services
  title: Services
  widget: list
  size: 3x2
  sparkline: true          # optional; only drawn when the tile is at least 3 wide
  values:
    - label: CPU
      source: api
      query: '/status $.items[*].cpu by @.name'
      unit: "%"
      decimals: 0
      warn: 70             # row turns warn above 70
```

`values` is required (at most 20 entries) and uses the same fields as `stat` tiles (`unit`, `decimals`, `warn`, `crit`, `max`).

## Rows

- A query that returns zero or one result gives one row, named by the `label`.
- A query with several results gives one row per result, sorted by name. With ` by @.x` in an `http` query (see [JSON path language](../sources/jsonpath.md)) the row name is `<label> <value of x>`, for example `CPU web`; with exactly one other label (`index`, `key`) that label's value is used the same way. Results that carry no number show their text instead of a value (for example `Synced`).
- Several `values` entries are listed one after another.
- The dot shows the status of the row's value (`ok`, `warn`, `error`; grey when unknown).

## Limits

- The backend delivers at most 20 rows per tile. Further rows are dropped and the tile message reads `+N rows hidden`.
- The tile shows as many rows as fit its height; the rest is summarised as a "+N more" line. Make the tile taller to see more.
- The sparkline needs `sparkline: true` and a tile width of at least 3 columns (`w >= 3`); narrower tiles show name and value only. It is drawn from the [history](../history.md).
