# Development

## Requirements

- Go 1.27
- Node 26 with npm
- [just](https://github.com/casey/just)
- Docker with buildx, only for image builds

## Everyday commands

```sh
just dev          # full local loop, see below
just test         # go test -race ./..., vitest, svelte-check
just build        # npm ci + vite build, then go build -> ./ezdash
just schema       # regenerate the JSON schemas in schema/
just image        # multi-arch image (amd64 + arm64), not loaded locally
just image-local  # image for the host platform, loaded as ezdash:dev
```

`just dev` starts these processes together:

| Process | Port | Purpose |
| --- | --- | --- |
| `fakeprom` | 9099 | fake Prometheus API with generated data |
| `fakejson` | 9098 | fake JSON API for the `http` source |
| `fakezabbix` | 9096 | fake Zabbix JSON-RPC (token `dev-token`) |
| `fakenetdata` | 9097 | fake Netdata API |
| `ezdash` | 8080 | the server, reading [`examples/dev`](https://github.com/mschultheis/ezDash/tree/main/examples/dev) directly |
| Vite | 5173 | frontend with hot reload; proxies `/api` to :8080 |

Open <http://localhost:5173>. Edits to `examples/dev/*.yaml` reload live.
That config has no auth, so the editor stays locked. Ctrl-C stops all
processes.

## Code layout

```
cmd/ezdash/          main, subcommands (check, schema, hash-password), logging, metrics
internal/config/     YAML loading, validation, templates, seeding
internal/config/widgets/  built-in widget templates (embedded)
internal/source/     source interface and implementations:
                       prometheus, zabbix, netdata, httpjson, script, registry
internal/engine/     polling, tile state, range queries, SSE fan-out
internal/history/    on-disk time-series store (history.ezh)
internal/check/      HTTP and TCP checks for status tiles
internal/server/     HTTP API, SSE, static frontend, kiosk endpoints
internal/auth/       proxy headers, built-in login, sessions, CSRF, rate limit, kiosk tokens
internal/editor/     config editing, validation, version history, rollback
internal/secrets/    ${EZDASH_SECRET_*} and ${file:...} resolution
internal/schema/     JSON schema generation
internal/theme/      theme files and built-in themes
internal/jsonpath/   JSONPath subset for the http source
internal/devtools/   fake sources for `just dev`
web/                 Svelte 5 frontend (Vite, uPlot, vitest)
schema/              generated JSON schemas (commit after `just schema`)
examples/            config/ (seed example), dev/ (dev loop), homelab/ (acceptance config)
deploy/              compose.yaml and a kustomize base
docs/                user documentation (published with MkDocs)
```

## Conventions

- **Dependencies.** The Go backend uses only the standard library plus
  `gopkg.in/yaml.v3` and `golang.org/x/crypto`. It builds with `CGO_ENABLED=0`.
- **Secrets** must never reach logs, API responses or error messages. The
  tests in `cmd/ezdash/logleak_test.go` and the redaction handler enforce
  this. New code that handles secrets needs a matching test.
- **Sources** implement the interface in `internal/source/source.go`. To add
  a source type:
  1. Create a new package under `internal/source/`.
  2. Register it with one `case` in `internal/source/registry/registry.go`.
  3. Add its config fields and validation in `internal/config`.
  4. Run `just schema`.
- **Config changes** need an updated JSON schema (`just schema`), an entry in
  the matching doc page, and a test in `internal/config`.
- **Acceptance.** [`examples/homelab`](https://github.com/mschultheis/ezDash/tree/main/examples/homelab) is a full
  real-world config. `examples/homelab_test.go` loads it in `go test`, so
  config changes that break it fail the build.
- **Commits** use Conventional Commits (`feat(scope): ...`,
  `fix(scope): ...`).

## Translations

UI text lives in `web/messages/<locale>.json`, one file per language, in the
[inlang message format](https://inlang.com/m/reootnfj/plugin-inlang-messageFormat).
[Paraglide JS](https://inlang.com/m/gerre34r/library-inlang-paraglideJs)
compiles the files into typed functions under `web/src/paraglide/`. That
folder is generated and not committed. The Vite build and `npm run i18n`
create it.

- Components read text through `S`, `S4` and `S5` in `web/src/lib/strings*.ts`,
  never as literals.
- Placeholders are written `{name}`. Literal braces are escaped as `\{` and
  `\}`. Plurals use a `count` input with a plural selector; see
  `s_warnings` for an example.
- Editor field labels come from the JSON schema (`x-ezdash-label`, in
  English) and are translated through the `field_<label>` entries.
- `lib/i18n.ts` resolves the language: first `?lang=`, then ezdash.yaml
  `language:` (the server writes it into `<html data-language>`), then the
  browser, then English.

To add a language:
1. Copy `web/messages/en.json` to `web/messages/<locale>.json` and translate
   it.
2. Add the locale to `locales` in `web/project.inlang/settings.json`.
3. Add it to `UILanguages` in `internal/config/load_i18n.go`, to the
   `language` enum in `internal/schema/schema.go`, and to `REGION` in
   `web/src/lib/i18n.ts`.
4. Run `just schema` and `just test`.

Unit tests run with German pinned (`web/src/test-setup.ts`).
`web/src/lib/i18n.test.ts` covers English.

## Tests

```sh
go test -race ./...            # backend
cd web && npm test             # vitest
cd web && npm run check        # svelte-check (types)
```

Before you send a change, run `just test` and `just build`, then run
`./ezdash check -config examples/homelab -allow-missing-secrets`.

## Documentation site

The pages in `docs/` are published to <https://mschultheis.github.io/ezDash/>
with [Zensical](https://zensical.org) (it reads `mkdocs.yml`). Preview them
locally:

```sh
python3 -m venv .venv && .venv/bin/pip install -r docs/requirements.txt
.venv/bin/zensical serve
```

Link to files outside `docs/` (examples, deploy) with full GitHub URLs, so the
links work on the site too.
