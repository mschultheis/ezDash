# Contributing to ezDash

Thanks for your interest in ezDash. Bug reports, ideas, docs fixes, widget
templates and code are all welcome. This page explains how to get a change
merged quickly.

## Before you start

- **Bugs:** search the [issues](https://github.com/mschultheis/ezDash/issues)
  first, then open one with the bug template. Include `ezdash version` and the
  config part that matters, with tokens and private hostnames removed.
- **Features:** open an issue or a
  [discussion](https://github.com/mschultheis/ezDash/discussions) before you
  write a large change, so we can agree on the approach first.
- **Security problems:** never in public issues. See [SECURITY.md](SECURITY.md).
- **New integrations** are usually a [widget template](docs/widget-templates.md):
  a YAML file under `internal/config/widgets/`, no Go code needed. These are
  the easiest contributions to review.
  Document each one on its own page `docs/integrations/<template>.md`, list
  it in `docs/integrations/index.md` and add it to `nav` in `mkdocs.yml`.
  Open an issue with the
  [integration request](https://github.com/mschultheis/ezDash/issues/new?template=integration-request.yml)
  form first. The full guide, checklist and the rules for changing an
  existing integration without breaking users are in
  [Write your own integration](docs/integrations/custom.md#contribute-an-integration).

## Development setup

You need Go 1.27, Node 26 with npm, and [just](https://github.com/casey/just).

```sh
git clone https://github.com/mschultheis/ezDash.git
cd ezDash
just dev     # fake data sources + server + Vite, open http://localhost:5173
just test    # Go race tests, vitest, svelte-check
```

[docs/development.md](docs/development.md) describes the code layout, the dev
loop and the conventions in detail.

## Making a change

1. Fork the repository and create a branch from `main`
   (`feat/zabbix-maps`, `fix/kiosk-reload`).
2. Keep the change focused: one feature or fix per pull request.
3. Add or update tests. Every bug fix gets a test that fails without it.
4. Run the checks locally:
   ```sh
   just test
   golangci-lint run ./...
   just schema        # only if you changed the config format
   just chart-lint    # only if you changed charts/ezdash
   ```
5. Update the docs in `docs/` when behaviour or config changes.
6. Open a pull request and fill in the template. CI must be green.

## Rules for code

- **Backend dependencies:** standard library plus `gopkg.in/yaml.v3` and
  `golang.org/x/crypto` only. Discuss new dependencies in an issue first.
- **Formatting:** `gofmt` for Go. Keep the existing style in the Svelte code.
- **Secrets** never reach logs, API responses, error messages or the browser.
  Code that handles secrets needs a test (see `cmd/ezdash/logleak_test.go`).
- **UI text** goes through `web/messages/en.json` and `web/messages/de.json`,
  never as literals. Add both languages; if you cannot write German, copy the
  English text and say so in the PR.
- **Config changes** need the JSON schema (`just schema`), docs, and a test in
  `internal/config`. `examples/homelab` must still load.
- **Deployment changes** (new env variable, port, volume) go into both the
  Helm chart (`charts/ezdash`: values, schema, README) and the kustomize base
  (`deploy/kubernetes`).

## Commit messages

ezDash uses [Conventional Commits](https://www.conventionalcommits.org/). The
changelog and release notes are generated from them, and CI checks the pull
request title.

```
<type>(<optional scope>): <summary in imperative mood>

<optional body: what and why>
```

| Type | Use for |
| --- | --- |
| `feat` | a new feature |
| `fix` | a bug fix |
| `docs` | documentation only |
| `refactor` | code change without a behaviour change |
| `perf` | a performance improvement |
| `test` | tests only |
| `build` | build system, Dockerfile, dependencies |
| `ci` | GitHub Actions |
| `chore` | anything else that does not touch the product |

Common scopes are the area you touch: `web`, `kiosk`, `editor`, `auth`,
`config`, `zabbix`, `prometheus`, `templates`, `i18n`. Mark breaking changes
with `!` (`feat(config)!: rename size to span`) and a `BREAKING CHANGE:`
footer.

Pull requests are squash-merged, so the PR title becomes the commit message.

## Releases

1. Open a pull request `chore(release): vX.Y.Z` that only updates the
   changelog: `just changelog vX.Y.Z`.
2. After it is merged, tag `vX.Y.Z` on `main` and push the tag.

The release workflow checks that CHANGELOG.md has the version, then builds the
binaries, the multi-arch image (`ghcr.io/mschultheis/ezdash`) and the Helm
chart, signs build provenance for all of them and writes the release notes
from the commits. Verify a download with
`gh attestation verify <file> -R mschultheis/ezDash`.

Versions follow [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html);
Git tags carry a `v` prefix (Go modules need it), image and chart tags do not.
Before 1.0, minor versions may contain breaking config changes, and the release
notes say so.

## Code of conduct

Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## License

By contributing, you agree that your contributions are licensed under the
[Apache License 2.0](LICENSE).
