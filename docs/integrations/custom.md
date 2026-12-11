# Write, use and contribute an integration

An integration is a [widget template](../widget-templates.md): one YAML file
that turns "a service with a JSON API" into a ready-made tile. You do not need
Go for it. This page shows how to write one from scratch, test it, keep it for
yourself or contribute it to ezDash, and how to change an existing one without
breaking other people's dashboards.

The page builds on three reference pages: the
[template format](../widget-templates.md), the
[`http` source](../sources/http.md) (authentication, session login) and the
[JSON path language](../sources/jsonpath.md). It does not repeat them.

## Use an integration

A built-in integration needs no file. Add a tile that names the template and
gives its params (each [integration page](index.md) lists them):

```yaml
# dashboard.yaml
- template: pihole
  params:
    url: http://pihole.home.example
    password: ${EZDASH_SECRET_PIHOLE}
```

- Secrets are never written into the file: use `${EZDASH_SECRET_<NAME>}` (an
  environment variable) or `${file:<path>}`. A param marked `secret: true`
  accepts nothing else.
- In the editor, **Integrations** opens the catalog: search, pick a card, fill
  the params and press **Test connection** to run the queries once before you
  save (details [below](#test-it)).
- A dashboard tile can override `id`, `title`, `icon`, `href`, `size`,
  `interval`, `range` and `check`; see
  [Overrides](../widget-templates.md#overrides).
- With discovery, a Docker label (`ezdash.template`, `ezdash.param.<name>`) or
  a Kubernetes annotation (`ezdash.io/template`, `ezdash.io/param.<name>`)
  names the template and its params. See [Discovery](../discovery.md).

## Where your own integrations live

Your own templates are files in the config directory:

```text
<config dir>/
  dashboard.yaml
  sources.yaml         # must exist, but can be empty: sources: {}
  widgets/
    shelfwatch.yaml      # template name = file name without .yaml
  icons/
    shelfwatch.svg       # optional icon, svg or png
```

- The name matches `[a-z0-9][a-z0-9-]*` and the file ends in `.yaml`; other
  files in `widgets/` are ignored, a `.yaml` file with a bad name is reported in
  the editor catalog.
- A file in `widgets/` **replaces** a built-in template of the same name as a
  whole. There is no merging: the built-in file is not read at all, so
  everything (params, sources, queries) comes from your file. The editor
  catalog marks such a card as `user-shadows-builtin`. Use this to fix a
  built-in for your service version; give a new name (`pihole-v5`) to add an
  integration next to it.
- Every other name is looked up in `widgets/` first, then among the built-ins.
  An unknown name is the error `unknown template (looked in widgets/ and
  built-ins)`.
- Templates are re-read whenever the configuration reloads, and ezDash watches
  `widgets/*.yaml` like the other config files. Save the file and the tile
  updates. If the new file is invalid, the previous config stays active and the
  error is logged.
- Icons: `meta.icon` names the icon of the catalog card. ezDash serves icons
  from `<config dir>/icons/<name>.svg` or `.png` first, then from the bundled
  set, then (unless `icons.remote: false` in `ezdash.yaml`) from the
  dashboard-icons CDN, which the server fetches and caches. See also
  [Icon colour](../widget-templates.md#icon-colour).

## Anatomy of a template

```yaml
ezdash_template: 1     # required
description: ...       # optional
meta: { ... }          # optional: catalog data and tile defaults
params: { ... }        # optional
sources: { ... }       # optional, local names
tile: { ... }          # the tile it produces
```

Unknown keys are an error. The full format is in
[Widget templates](../widget-templates.md); this table is the short form of
`meta`, which is what makes a template show up properly in the catalog:

| `meta` key | Meaning |
| --- | --- |
| `name` | display name in the catalog |
| `category` | one of `infrastructure`, `network`, `security`, `storage`, `media`, `downloads`, `home`, `monitoring`, `productivity`, `other` |
| `icon` | icon name (see above) |
| `docs` | link to the service's own API documentation |
| `service_version` | the service version you wrote it against |
| `verified` | how you checked the queries: `live` (against a running service), `source` (from its source code), `docs` (from its documentation only) |
| `family`, `backend` | only together; groups the same view on different backends (`prometheus`, `zabbix`, `netdata`, `influx`, `glances`). Built-in use, you rarely need it |
| `href` | default link of the tile (a tile's own `href` wins) |
| `check` | default status check of the tile (a tile's own `check` wins; platform health from Docker or Kubernetes wins over it, see [Discovery](../discovery.md#discovered-tiles)) |
| `hints` | your own help text per [error class](#errors-and-hints), shown next to a failing tile |

Be honest in `verified`: `docs` is a perfectly good value for a template you
wrote from the manual; `live` means you ran it against the real thing.

## Worked example: Shelfwatch

Shelfwatch is a fictional inventory service at `https://app.home.example`. It
answers `GET /api/v1/stats` for a bearer token (and, for multi-tenant setups, an
optional `X-Tenant` header):

```json
{
  "version": "2.4.1",
  "items": { "total": 1280, "low_stock": 7 },
  "queue": [ { "state": "running" }, { "state": "failed" }, { "state": "done" } ]
}
```

The service has a health endpoint `GET /healthz` that needs no token. We want a
`list` tile with the item count, the low-stock count, running and failed import
jobs and the version.

### 1. The template

Create `<config dir>/widgets/shelfwatch.yaml`:

```yaml
ezdash_template: 1
description: Item counts and import queue of a Shelfwatch inventory server
meta:
  name: Shelfwatch
  category: productivity
  docs: https://app.home.example/docs/api
  service_version: "2.4"
  verified: docs
  href: "{{url}}"
  check: { http: "{{url}}/healthz" }
  hints:
    auth: "Create an API token in Shelfwatch (Settings, API tokens) and check the secret."
    forbidden: "The token needs the read:stats scope."
    not_found: "Shelfwatch before 2.0 has no /api/v1/stats endpoint."
params:
  url:    { required: true, description: "Shelfwatch base URL, e.g. https://app.home.example" }
  token:  { required: true, secret: true, description: "API token as a secret reference" }
  tenant: { default: "", description: "Optional tenant id (sent as X-Tenant)" }
  title:  { default: "Shelfwatch", description: "Tile title" }
sources:
  shelf:
    type: http
    url: "{{url}}"
    timeout: 5s
    headers:
      Authorization: "Bearer {{token}}"
      X-Tenant: "{{tenant}}"
tile:
  title: "{{title}}"
  widget: list
  size: 2x2
  values:
    - { label: Items,     source: shelf, query: "/api/v1/stats $.items.total", decimals: 0 }
    - { label: Low stock, source: shelf, query: "/api/v1/stats $.items.low_stock", decimals: 0, warn: 0 }
    - { label: Importing, source: shelf, query: '/api/v1/stats $.queue[?(@.state == "running")] | count', decimals: 0 }
    - { label: Failed jobs, source: shelf, query: '/api/v1/stats $.queue[?(@.state == "failed")] | count', decimals: 0, warn: 0, crit: 2 }
    - { label: Version,   source: shelf, query: "/api/v1/stats $.version" }
```

What each part does:

- `params.url` is required and not secret, `params.token` is a secret. The
  source's `url` starts with `{{url}}`: that is the
  [secret destination rule](../widget-templates.md#where-secrets-may-go), which
  makes sure the token can only be sent to the host the user typed in. Break it
  (a fixed `https://...` url, `{{url}}@other.example`, `insecure_tls: true`) and
  loading fails.
- `X-Tenant: "{{tenant}}"`: a header that uses an optional param is left out
  when the param is empty, so most users never send it. The same holds for
  `Authorization: "Bearer {{token}}"` with an optional token.
- Every `query` is `[<path>] <expression>`. The path (it starts with `/`) is
  appended to the source's `url`; fetches of the same path within about two
  seconds are one request, so the five values cost one call.
- `meta.href` makes the tile link to the service and `meta.check` gives it a
  status dot from `/healthz` even if the token is wrong.
- `meta.hints` replace the generic hint for the three errors you can predict.

### 2. The tile and the secret

```yaml
# dashboard.yaml
pages:
  - name: Home
    groups:
      - name: Services
        tiles:
          - id: shelfwatch
            template: shelfwatch
            params:
              url: https://app.home.example
              token: ${EZDASH_SECRET_SHELFWATCH}
              # tenant: acme          # optional
```

Provide the secret to the ezDash process, for example `EZDASH_SECRET_SHELFWATCH`
in the container environment, or point at a file with
`token: ${file:/run/secrets/shelfwatch}`. Give the service token the least
privilege the service offers (here: a read-only stats scope).

`sources.yaml` must exist (ezDash refuses to load without it), but it can be
empty: `sources: {}`. It needs no entry for Shelfwatch: the source declared in the template is created
automatically (`tpl:shelfwatch:shelf:<hash>`), and ten Shelfwatch tiles for one
server share it.

### 3. Mapping raw values

Services rarely answer exactly what the tile should show. The tools you have:

| You want | Use |
| --- | --- |
| a number | `$.items.total`; numeric strings (`"7"`) and booleans (`true` is 1) count as numbers |
| a count of things in a state | a filter and an aggregate: `$.queue[?(@.state == "failed")] \| count` |
| a sum, average, min or max | `\| sum`, `\| avg`, `\| min`, `\| max` |
| one row per element | `$.queue[*].pending by @.name`: the row is named `<label> <name>` |
| a text | any string value is shown as text (`Version` above); it has no number, so no status |
| a colour | `warn`, `crit` on the value; they are **strict** (`warn: 0` is amber for 1 and up) and with `below: true` fire when the value is below. Plain numbers only: placeholders do not work in them |

Filter comparisons are strictly typed: `"3"` does not equal `3`. An object or
array as the final value is the error `value at ... is not a scalar`; select a
field or aggregate instead. The full syntax is the
[JSON path language](../sources/jsonpath.md). For `{{param}}` in a query, label
or unit, and for optional entries with `when`, see
[Placeholders](../widget-templates.md#placeholders) and
[Conditional values](../widget-templates.md#conditional-values-when).

If the service does not use a plain bearer token, the `http` source has
[`basic_auth`](../sources/http.md#basic-authentication), a
[session `login`](../sources/http.md#session-login) (Pi-hole v6 and Synology
DSM are templates built on it) and [`oauth2`](../sources/http.md#oauth2-workload-identity)
for tokens from an identity provider. Secrets in a JSON body are inserted
JSON-escaped, in a form body URL-encoded, so a password with `"` or `&` works
without you doing anything.

## Test it

Test from the cheapest step to the most realistic. Replace `<dir>` by your
config directory (`/config` in the container).

1. **Validate the file and the config** (no network, no secrets needed):

   ```sh
   ezdash check -config <dir> -allow-missing-secrets
   ```

   It loads the config with the real loader, expands your tile, checks the
   template (format, `meta`, the secret rules, placeholders, source names,
   widget) and prints `ok: 1 pages, 1 tiles, 1 sources`. Only templates a tile
   uses are checked. Without `-allow-missing-secrets`, an unset
   `EZDASH_SECRET_*` variable is an error, which is what you want in CI of your
   own config. Exit code 0 ok, 1 invalid, 2 usage.

2. **Run the queries once** against the real service (needs the real secrets):

   ```sh
   EZDASH_SECRET_SHELFWATCH=... ezdash check -config <dir> -probe
   ```

   For every tile with queries it prints each request (method, path, status,
   duration) and each value, and for a failing step the error class and the
   hint. `-probe` cannot be combined with `-allow-missing-secrets` (the
   placeholder would be sent to the service as a credential). Against the
   example, with a fake server:

   ```text
   ok: 1 pages, 1 tiles, 1 sources
   tile shelfwatch (shelfwatch)
     request GET /api/v1/stats 200 1ms
     value Items = 1280
     value Low stock = 7
     value Importing = 1
     value Failed jobs = 1
     value Version = 2.4.1
   ```

   And with a wrong token, using the hint from `meta.hints`:

   ```text
   tile shelfwatch (shelfwatch)
     request GET /api/v1/stats 401 0ms auth: HTTP 401: token rejected
     hint: Create an API token in Shelfwatch (Settings, API tokens) and check the secret.
     value Items auth: HTTP 401: token rejected
     ...
   ```

   Errors and output never contain the token, the host or the query string.

3. **Live**: save the file into `widgets/`. ezDash reloads, and the tile shows
   up with its values and, when a query fails, the short message and the hint.
   An invalid file keeps the old config and logs the error.

4. **In the editor**: **Integrations** lists built-in and your own templates (a
   file that fails to load is listed as an error below the catalog; it is not
   offered). The tile form has **Test connection**, which expands the tile
   exactly like the loader, runs its queries once with fresh sources and shows
   the steps, the answer's content type, the start of the answer and your
   hints. It does not save anything and is rate limited to 10 tests per minute
   and session.

5. **Discovery** panel: if you attach the template with labels (see above), the
   Discovery panel lists the object as a tile or, if the labels do not
   load, as skipped with the reason.

## Errors and hints

Every failed request of an `http` source falls into one class. The tile shows
the short message, the detail adds the hint (yours from `meta.hints`, else the
default). The table of classes and default hints is on the
[Integrations overview](index.md#error-classes-and-hints). Typical mistakes in
your own template and what you see:

| Mistake | What you see |
| --- | --- |
| no `ezdash_template` | `widgets/shelfwatch.yaml: missing ezdash_template (current format version is 1)` |
| unknown or misspelled key | `yaml: unmarshal errors: line 34: field colour not found in type config.tplBinding` (the type is `config.tplTile` for a tile key, `config.tplSource` for a source key) |
| unknown `meta.category` | `meta.category: unknown category "tools"` |
| unknown error class in `meta.hints` | `meta.hints.authn: unknown error class` |
| a `${...}` reference in the template | `sources.shelf.headers.Authorization: secret references must come from a param marked secret: true` |
| secret param in a tile field | `tile.title: param "token" is secret and may only be used in sources (...)` |
| source url does not start with a required param | `sources.shelf.url: a source that uses secret param "token" must start with a required url param ({{name}})` |
| misspelled placeholder | `unknown placeholder {{tittle}}` |
| value uses a source that is not declared | `unknown source "shef"` |
| bad `widget` | `unknown widget "lst"` |
| tile gives an undeclared param or omits a required one | `unknown param "x"` / `missing required param "url"` |
| `url` wrong at run time (web UI instead of API) | class `format`: `answer is not JSON (looks like an HTML page)` |
| wrong path | class `not_found`: `HTTP 404 on /api/v1/stats` |
| filter matches nothing / field renamed | class `no_value`: `... matched nothing` |

All config errors are prefixed with the dashboard tile that uses the template
(`dashboard.yaml: pages[0].groups[0].tiles[0]: template "shelfwatch": ...`).

## Contribute an integration

If your template is useful to others, send it to ezDash. New integration, a fix
to an existing one or an extension of one are all welcome.

1. **Open an issue first** for a new service, with the
   [integration request](https://github.com/mschultheis/ezDash/issues/new?template=integration-request.yml)
   form: service, API docs link, auth method, the values that matter, and
   whether you can test it. If you already have the template, say so there.
   Bugs in an existing integration use the bug template, ideas for extending
   one the feature request.
2. **Set up** as in [CONTRIBUTING.md](https://github.com/mschultheis/ezDash/blob/main/CONTRIBUTING.md)
   (Go, Node, `just`). You do not need a running ezDash UI for a template.

### Where things live

| Piece | Location |
| --- | --- |
| the template | `internal/config/widgets/<name>.yaml` (embedded into the binary) |
| expected shape | `builtinWant` in `internal/config/templates_builtin_test.go`: widget and number of values |
| tests, fake services, fixtures | `internal/templatetest/` (`fake`, `load`, `values` helpers; JSON answers in `testdata/<service>/`) |
| icon | `internal/icons/svg/<name>.svg` and a row in `internal/icons/svg/LICENSES.md` |
| docs | `docs/integrations/<name>.md`, a row in `docs/integrations/index.md`, a nav entry in `mkdocs.yml` |
| UI strings | `web/messages/en.json` and `de.json`, only if you add UI text (a template alone does not) |

### Checklist

- [ ] Template at `internal/config/widgets/<name>.yaml`, name `[a-z0-9][a-z0-9-]*`,
      `ezdash_template: 1`.
- [ ] `meta` complete: `name`, `category`, `icon`, `docs` (an `https` link to
      the service's API documentation) and `verified`.
      `TestBuiltinMetaComplete` fails otherwise. If no icon can be bundled
      legally, add the template to `noIcon` in
      `internal/templatetest/meta_test.go` with the reason.
- [ ] `verified` is honest (`live`, `source` or `docs`), and `service_version`
      says which version you checked.
- [ ] `builtinWant` has an entry for the template. If your template belongs to a
      family (`meta.family`, `meta.backend`), keep its params consistent with
      the other variants: `TestFamilyParamsConsistent` checks `url`, `token`
      (secret) and `title` and the required set.
- [ ] A fixture-based test in `internal/templatetest/`: a fake server with the
      real shape of the service's answers (fixtures in `testdata/<service>/`),
      the template loaded with `load`, and the expected values compared with
      `values`. Add the **failure case**: a wrong token must give the
      `auth` class, no secret in the output, and (if you set one) the hint from
      `meta.hints`. Use `statusOf` to assert that `warn`/`crit` thresholds turn
      the right values amber or red.
- [ ] Icon: only an SVG or PNG whose licence allows redistribution (the bundled
      set is [homarr-labs/dashboard-icons](https://github.com/homarr-labs/dashboard-icons),
      Apache-2.0). Record the source and licence in `LICENSES.md`. No
      icon is better than an unlicensed one. Unbundled names still resolve
      from the dashboard-icons CDN unless `icons.remote: false` is set, so
      `meta.icon` may name such an icon in your own template; built-ins need
      a bundled one (`TestBuiltinMetaComplete`).
- [ ] Docs page `docs/integrations/<name>.md` in the style of the existing
      ones (supported versions, params, authentication and the least-privilege
      token, requests and fields used, verification, a copyable tile), a row in
      `docs/integrations/index.md`, and a `nav` entry under "Integrations" in
      `mkdocs.yml` after the overview. `zensical build --strict` must pass.
- [ ] No real hostnames, domains, IPs, user names or tokens anywhere (code,
      fixtures, docs): use `home.example`, `*.home.example` and
      `192.0.2.x` / `198.51.100.x`.
- [ ] en and de strings in `web/messages/` for any new UI text.
- [ ] `just test` and `golangci-lint run ./...` pass; `gofmt -l` prints nothing.
- [ ] A screenshot of the tile in the PR is welcome, not required.
- [ ] Commit and PR title follow Conventional Commits, for example
      `feat(templates): add shelfwatch integration`.

### Fix or extend an existing integration

People have the template in their `dashboard.yaml`, so a change must keep
their config loading and their tile working:

- **Never rename or remove a param**, and never turn an optional param into a
  required one. A tile that gives a param the template no longer knows fails
  with `unknown param`. To rename, add the new param and keep the old one as a
  fallback (`default: "{{old}}"` on the new one).
- **Add params as optional** with a default that keeps the old behaviour.
- **Keep the value `label`s** (they identify the rows) and the order, unless the label itself is the bug. Add new
  values at the end; a changed `builtinWant` count is intended and visible in
  review.
- **Keep the secret rules**: a new source that uses a secret param still has to
  start with a required `{{url}}` param.
- Keep names stable: the template name, `meta.family` and `meta.backend`.
- A different API version that is incompatible (Pi-hole v5 vs v6) gets a new
  template name, not a rewrite of the old one.
- For a fix, add a fixture and test that fail without it, and update
  `verified`/`service_version` and the docs page.
- Anything the PR changes in behaviour goes into the PR description and,
  when users must act, into the commit footer as `BREAKING CHANGE:`.

If a template has a bug, a local file with the same name in `widgets/` is a
quick workaround while the fix is under review.
