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

| Name             | Params                                                                                            | Shows                             |
| ---------------- | ------------------------------------------------------------------------------------------------- | --------------------------------- |
| `netdata-host`   | `url` (required), `token` (secret), `title`                                                       | CPU, RAM, load (sparkline)        |
| `zabbix-host`    | `url`, `token` (secret), `host` (all required), `title`                                           | CPU, RAM, load (sparkline)        |
| `argocd`         | `url`, `token` (secret) (required), `title`                                                       | Apps, Synced, OutOfSync, Degraded |
| `grafana-alerts` | `url`, `token` (secret) (required), `title`                                                       | Firing, Pending alerts            |
| `home-assistant` | `url`, `token` (secret), `entity_1` (required), `entity_2..3`, `label_1..3`, `unit_1..3`, `title` | up to three entity states         |
| `unifi`          | `url`, `key` (secret) (required), `site`, `title`                                                 | WAN, LAN/WLAN users, devices      |
| `longhorn`       | `url` (required), `title`                                                                         | Volumes, Degraded, Capacity, Available |
| `technitium`     | `url`, `token` (secret) (required), `title`                                                       | Queries, Blocked, Clients (1 h)   |
| `tailscale`      | `url`, `token` (secret) (required), `tailnet`, `title`                                            | Devices, Online, Updates          |
| `nfsensei`       | `url`, `key` (secret) (required), `*_query`, `title`                                              | Version, CPU, RAM, Gateway (field names unverified) |
| `nfsensei-probes`| `url` (required), `device`, `title`                                                              | Ping, RTT, DNS 1 h, DNS answer    |
| `mikrotik-mktxp` | `url`, `router` (required), `title`                                                               | Ports up, Traffic, CPU, Temp      |
| `fritzbox-exporter` | `url` (required), `title`                                                                      | Uptime, WAN in/out, DSL sync      |

Setup details for the service templates (tokens, permissions, examples) are in
[Integrations](integrations/index.md). To write one yourself, see
[Write your own integration](integrations/custom.md).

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

Top-level keys: `ezdash_template`, `description`, `params`, `sources`, `meta`,
`tile`.
Unknown keys are an error.

- `params.<name>`: `required` (bool), `secret` (bool), `default` (string),
  `description` (string). Names match `[a-z_][a-z0-9_]*`.
- `sources.<local>`: `type`, `url`, `headers`, `timeout`, `token`, and for
  type `http` also `method`, `body`, `insecure_tls`, `basic_auth` (`user`,
  `password`) and `login` (see [Session login](sources/http.md#session-login)),
  with the same meaning as in `sources.yaml` (these fields on another type are
  an error; `basic_auth` cannot be combined with an `Authorization` header).
  Type `influxdb` takes `database` and may also set `basic_auth`; a secret
  param is not allowed in `database`.
  Script sources are not allowed in templates. A source that uses a secret
  param must follow [Where secrets may go](#where-secrets-may-go); no template
  source may set a `Host` header, in `headers` or in `login.headers`.
- `tile`: `title`, `icon`, `href`, `widget`, `size`, `check`, `values`,
  `sparkline`, `series`, `range`, `interval`. (`id` is not allowed; it is set on
  the dashboard tile.) `values` and `series` entries take the same fields as in
  `dashboard.yaml`, plus `when` (see [Conditional values](#conditional-values-when));
  their `source` is a local source name from `sources:` or a global source from
  `sources.yaml`.

## Metadata (`meta`)

The optional `meta` block describes the template for the integrations view and
gives tiles sensible defaults. All keys are optional; a template without `meta`
works as before.

```yaml
meta:
  name: Argo CD
  category: infrastructure
  icon: argo-cd
  docs: https://argo-cd.readthedocs.io/
  service_version: "2.13"
  verified: live
  href: "{{url}}"
  check: { http: "{{url}}/healthz" }
  hints:
    auth: "Create an API token for an account with applications, get."
    forbidden: "The account needs read access on applications."
```

- `name`, `icon`, `docs`, `service_version`: display name, icon name (see
  `icon_color` below), documentation URL and the service version the template
  was written against.
- `category`: one of `infrastructure`, `network`, `security`, `storage`,
  `media`, `downloads`, `home`, `monitoring`, `productivity`, `other`.
- `verified`: how the queries were checked, `live` (against a running
  service), `source` (service source code) or `docs` (documentation only).
- `family` and `backend`: set together to group templates that show the same
  thing from different backends (file name `<family>-<backend>`). `backend` is
  one of `prometheus`, `zabbix`, `netdata`, `influx`.
- `href`, `check`: defaults for the tile. They apply only when `tile.href` or
  `tile.check` is empty, and a dashboard tile's own `href` and `check` still
  win. Placeholders are substituted; a secret param is not allowed here (same
  rule as for other tile fields).
- `hints`: short help texts per error class, shown next to a failing tile.
  Keys: `unreachable`, `tls`, `redirect`, `auth`, `forbidden`, `login`,
  `not_found`, `format`, `no_value`, `server`. Values may use placeholders.

Like all template text, `meta` must not contain `${...}` references.

### Icon colour

A dashboard tile can set `icon_color: mono` or `brand` to override the
dashboard-wide `icon_style` (`ezdash.yaml`, default `mono`: the icon takes the
text colour; `brand` shows the original colours). Templates cannot set it.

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
- A secret param may only be used in a source's `token`, `headers` values,
  `url`, `body`, `basic_auth`, `login.body`, `login.headers` values or the
  query part of `login.path` (after the first `?`) - not in other login fields,
  tile fields (title, href, queries, labels, `when`, ...) or in other params'
  defaults. The source must also send it only to the
  user's own URL, see [Where secrets may go](#where-secrets-may-go).
- Unknown params (not declared by the template) are an error.
- `params:` on a tile without `template:` is an error.

YAML quoting: values containing `:` or `,` or starting with `$`, `{` or `*`
need quotes inside flow style (`{ ... }`), e.g. `"{{host}}:system.cpu.util"`.

## Where secrets may go

A template source that uses a secret param anywhere (`url`, `token`, a header
value, `body`, a `basic_auth` field or `login.path`/`login.body`/a
`login.headers` value) must send it only to the URL the dashboard user gave
(the login request always goes to the source's own scheme and host, so it
needs no rule of its own):

1. Its `url` must **start with** `{{p}}` (whitespace inside the braces is fine),
   where `p` is a param with `required: true` (so it has no default) that is not
   itself secret.
2. The value of `p` must be an absolute `http` or `https` URL with a host, e.g.
   `http://ha:8123` or `https://zabbix.example.com/`. `ha:8123` is rejected.
3. After substitution (secret params still as their `${...}` references) the
   final `url` must parse and have the same scheme and host, including the
   port, as the value of `p` (compared case-insensitively). The template may
   append a path or query (`{{url}}/api/states?x={{token}}` is fine), but not
   change the host (`{{url}}@evil.example`, `{{url}}.evil.example`,
   `{{url}}:9999`). This also holds when another param is appended
   (`{{url}}{{path}}`): whatever `path` is, the host must stay the same.
4. It must not set `insecure_tls: true`: a template could otherwise turn off
   certificate checks on the user's `https` URL while sending the secret. For a
   server with a self-signed certificate, define the source in `sources.yaml`
   instead.
5. Templates may not set the `Host` header (any case), secret or not.

Scheme and host are compared with ASCII-only case folding, so look-alike
Unicode characters (e.g. the Kelvin sign U+212A for `k`) count as a different
host.

The rule applies to the source as written in the template: a source that
inserts an optional secret param must follow it even when the tile leaves that
param empty. Sources without secret params may point anywhere.

Decision: why the secret is bound to the user's URL param and not to a host
allow-list. The user already names the target by giving the URL; an allow-list
adds a second place to configure and still lets a template pick any listed
host for any secret. Binding the secret to the user's own URL param closes the
gap that a template could send a dashboard-supplied secret to a host of its
choosing, with zero extra configuration.

## Conditional values (`when`)

A `values` or `series` entry in a template may have `when:`, a string with
placeholders. After substitution, if it is empty (whitespace counts as empty),
the entry is dropped from the tile. Use it for optional params:

```yaml
params:
  entity_1: { required: true }
  entity_2: { default: "" }
tile:
  widget: stat
  values:
    - { label: A, source: ha, query: "{{entity_1}}" }
    - { label: B, source: ha, query: "{{entity_2}}", when: "{{entity_2}}" }
```

If every entry of a tile is dropped, loading fails (`every value is disabled
by when`). `when` is only allowed in templates; in `dashboard.yaml` it is an
unknown field. A secret param cannot be used in `when`.

## Placeholders

`{{name}}` is replaced by the param value in string fields of the template:
param defaults, source `type`/`url`/`timeout`/`token`/header values/`method`/
`body`/`basic_auth.user`/`basic_auth.password`/every `login` string, and the
tile's `title`,
`icon`, `href`, `size`, `range`, `interval`,
`check.http`, `check.tcp` and each binding's `label`, `source`, `query`, `unit`
and `when`. Whitespace
inside the braces is ignored. Inserted values are not scanned again. Using a name
that is not a declared param is an error. Placeholders do not work in `widget`,
`sparkline`, numbers (`decimals`, `warn`, `crit`, `max`) or booleans (`insecure_tls`).

A source header whose value uses a param that is empty (an unset optional
param, e.g. `Authorization: "Bearer {{token}}"`) is left out of the source, and
sources never send a header whose final value is empty.

## Overrides

A dashboard tile may override these fields of the expanded tile; the value is
used literally (no placeholders): `id`, `title`, `icon`, `href`, `size`,
`interval`, `range`, `check`.

`widget`, `values`, `series` and `sparkline` come from the template and cannot
be set next to `template:`.

## Implicit sources

Sources declared in a template are added automatically; they are not listed in
`sources.yaml`. Each one is named `tpl:<template>:<local>:<hash>`, where the
hash covers type, url, token, timeout, headers and, if set, method, body,
insecure_tls, database, basic_auth and login (as written, never secret values). Tiles that
produce the same source share it, so ten `zabbix-host`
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
... template "t": sources.s.url: a source that uses secret param "token" must start with a required url param ({{name}})
... template "t": sources.s.url: url host changed by the template (ha:8123 → evil.example)
... template "t": sources.s.url: url does not parse after substitution
... template "t": param "url" must be an absolute http(s) URL
... template "t": sources.s.insecure_tls: not allowed on a source that uses secret param "token" (use a source in sources.yaml for self-signed certificates)
... template "t": sources.s: method: must be GET or POST
... template "t": every value is disabled by when
... tiles[0]: params require template
widgets/t.yaml: params.url: required and default are mutually exclusive
widgets/t.yaml: params.Host: invalid param name (use [a-z_][a-z0-9_]*)
widgets/t.yaml: sources.zbx.url: secret references must come from a param marked secret: true
widgets/t.yaml: sources.s.headers.Host: templates may not set the Host header
widgets/t.yaml: tile.title: param "token" is secret and may only be used in sources (url, token, headers, body, basic_auth, login)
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
