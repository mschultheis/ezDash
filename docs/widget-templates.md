# Widget templates

A widget template is a reusable tile definition with parameters. A dashboard
tile references it with `template:` and fills in the parameters; ezDash expands
it into an ordinary tile (and the sources it needs) when the configuration is
loaded.

```yaml
# dashboard.yaml
- template: zabbix-host
  params:
    url: https://zabbix.example.com
    token: ${EZDASH_SECRET_ZABBIX_TOKEN}
    host: nas01
  size: xl            # optional override
```

Built-in templates:

| Name           | Params                                            | Shows                          |
| -------------- | ------------------------------------------------- | ------------------------------ |
| `netdata-host` | `url` (required), `token` (secret), `title`       | CPU, RAM, load (sparkline)     |
| `zabbix-host`  | `url`, `token` (secret), `host` (all required), `title` | CPU, RAM (sparkline)     |

Your own templates live in `<config dir>/widgets/<name>.yaml`. A file of the
same name there takes precedence over a built-in template. Template names match
`[a-z0-9][a-z0-9-]*`. Templates are re-read when the configuration reloads.

## File format

```yaml
ezdash_template: 1            # required, format version
description: Short text       # optional
params:                       # optional
  url:   { required: true, description: "Base URL" }
  token: { secret: true, description: "Bearer token as a secret reference" }
  title: { default: "{{host}}", description: "Tile title" }
sources:                      # optional, local names
  zbx: { type: zabbix, url: "{{url}}", token: "{{token}}" }
tile:
  title: "{{title}}"
  widget: stat
  size: l
  sparkline: true
  values:
    - { label: CPU, source: zbx, query: "{{host}}:system.cpu.util", unit: "%" }
```

Top-level keys: `ezdash_template`, `description`, `params`, `sources`, `tile`.
Unknown keys are an error.

- `params.<name>`: `required` (bool), `secret` (bool), `default` (string),
  `description` (string). Names match `[a-z_][a-z0-9_]*`.
- `sources.<local>`: `type`, `url`, `headers`, `timeout`, `token`, with the same
  meaning as in `sources.yaml`.
- `tile`: `title`, `icon`, `href`, `widget`, `size`, `check`, `values`,
  `sparkline`, `series`, `range`, `interval`. (`id` is not allowed; it is set on
  the dashboard tile.) `values` and `series` entries take the same fields as in
  `dashboard.yaml`; their `source` is a local source name from `sources:` or a
  global source from `sources.yaml`.

## Version and compatibility

`ezdash_template: 1` is the only format version. A file without it is rejected,
as is a version below 1. A file with a newer version than the running ezDash
supports is rejected with a hint to update ezDash; ezDash never guesses at
unknown formats.

## Parameters

- `required: true` - the tile must provide the param (a non-empty value),
  otherwise loading fails. `required` and `default` cannot be combined.
- `default` - used when the param is not given. A default may itself contain
  `{{other_param}}` placeholders (resolved in one pass against the given values
  and the other params' raw defaults).
- `secret: true` - the value must be a secret reference
  (`${EZDASH_SECRET_<NAME>}` or `${file:<path>}`, see the README). Plain text is
  rejected. A secret param that is not required may be left empty.
- Secret references are only accepted in params marked `secret: true`. The
  template file itself must not contain `${...}` anywhere (param defaults,
  sources, tile fields); secrets always come from the dashboard via a secret
  param. This is checked again after substitution, so a reference assembled
  from parts (e.g. a param `$` followed by `{EZDASH_SECRET_X}`) is rejected too.
- A secret param may only be used in a source's `token`, `headers` values or
  `url` - not in tile fields (title, href, queries, labels, ...) or in other
  params' defaults.
- Unknown params (not declared by the template) are an error.
- `params:` on a tile without `template:` is an error.

YAML quoting: values containing `:` or `,` or starting with `$`, `{` or `*`
need quotes inside flow style (`{ ... }`), e.g. `"{{host}}:system.cpu.util"`.

## Placeholders

`{{name}}` is replaced by the param value in string fields of the template:
param defaults, source `type`/`url`/`timeout`/`token`/header values, and the
tile's `title`, `icon`, `href`, `size`, `range`, `interval`, `check.http`,
`check.tcp` and each binding's `label`, `source`, `query` and `unit`. Whitespace
inside the braces is ignored. Inserted values are not scanned again. Using a name
that is not a declared param is an error. Placeholders do not work in `widget`,
`sparkline`, numbers (`decimals`, `warn`, `crit`, `max`) or booleans.

## Overrides

A dashboard tile may override these fields of the expanded tile; the value is
used literally (no placeholders): `id`, `title`, `icon`, `href`, `size`,
`interval`, `range`, `check`.

`widget`, `values`, `series` and `sparkline` come from the template and cannot
be set next to `template:`.

## Implicit sources

Sources declared in a template are added automatically; they are not listed in
`sources.yaml`. Each one is named `tpl:<template>:<local>:<hash>`, where the
hash covers type, url, token, timeout and headers (as written, never secret
values). Tiles that produce the same source share it, so ten `zabbix-host`
tiles for one Zabbix server use a single source. A template tile may also
use a global source from `sources.yaml` by name.

## Errors

Errors name the file and tile. Examples:

```
dashboard.yaml: pages[0].groups[0].tiles[0]: template "zabbix-host": missing required param "host"
... template "zabbix-host": param "token" must be a secret reference like ${EZDASH_SECRET_NAME}
... template "t": unknown param "colour"
... template "t": unknown placeholder {{hots}}
... template "nope": unknown template (looked in widgets/ and built-ins)
... template "t": widget, values, series and sparkline come from the template
... template "t": widgets/t.yaml: missing ezdash_template (current format version is 1)
... template "t": widgets/t.yaml: format version 2 is newer than supported (1); update ezDash
... template "t": sources.s: unknown type "influx"
... tiles[0]: params require template
widgets/t.yaml: params.url: required and default are mutually exclusive
widgets/t.yaml: params.Host: invalid param name (use [a-z_][a-z0-9_]*)
widgets/t.yaml: sources.zbx.url: secret references must come from a param marked secret: true
widgets/t.yaml: tile.title: param "token" is secret and may only be used in sources (token, headers, url)
```

## Query syntax

### Zabbix

`<host>:<item key>`, split at the first `:`. The host is the technical host
name. The key may contain `:` and brackets, e.g. `nas01:net.if.in["eth0"]`.

- A `*` in the key is a wildcard search (`nas01:net.if.*`). If several items
  match, each becomes its own series (or sample), labelled with the item key and
  item name (the host is fixed by the query). Non-numeric items (text, log)
  matched by a wildcard are skipped; an exact key that is not numeric is an
  error.
- Ranges up to 48 h use `history.get`; longer ranges use `trend.get`.
- Auth: a bearer token from Zabbix 6.4 on; older versions take the token in the
  `auth` body field. The `token` is required and only accepted as a secret
  reference.

### Netdata

Netdata v1 `/api/v1/data`. A query is a chart, optionally with dimensions:

- `system.cpu` - all dimensions of the chart
- `system.ram{used}` - one dimension
- `net.eth0{received,sent}` - several dimensions

Without `sum(...)` each dimension becomes its own series (or sample), labelled
with its dimension name; a `sum(...)` result is labelled with the chart.

Wrappers, each usable once and combinable: `sum(...)` adds the dimensions,
`abs(...)` takes absolute values (net charts report outgoing traffic as
negative), `pct(...)` expresses the selected dimensions as a percentage of all
dimensions of the chart, e.g. `pct(system.ram{used})`, `sum(abs(net.eth0))`.

Values are in Netdata's chart units: `system.cpu` in percent, `net.*` in
kilobits per second. Set `unit:` accordingly. The `token` is optional and, if
set, is sent as a bearer token.
