# Changelog

All notable changes to ezDash are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html).

## [0.3.1](https://github.com/mschultheis/ezDash/releases/tag/v0.3.1) - 2026-12-16

### Features

- **web:** Open a list of failing tiles from the header summary (#29)

## [0.3.0](https://github.com/mschultheis/ezDash/releases/tag/v0.3.0) - 2026-12-11

### Features

- **integrations:** Add ten templates written from API documentation (#19)
- **integrations:** Add eight templates and a bearer prefix for session login (#20)
- **sources:** Oauth2 client credentials, token exchange and keyless workload identity (#21)
- **auth:** Native OpenID Connect sign-in (#23)

### Documentation

- **auth:** Combine sign-in methods and add an authentik OIDC example (#24)

### CI

- **docs:** Render the release version into the docs header (#22)

## [0.2.3](https://github.com/mschultheis/ezDash/releases/tag/v0.2.3) - 2026-12-10

### Bug fixes

- **integrations:** Verify eight homelab templates live and fix two queries (#16)
- **integrations:** Verify 22 Docker-testable templates live (#17)

## [0.2.2](https://github.com/mschultheis/ezDash/releases/tag/v0.2.2) - 2026-12-10

### Documentation

- Product home page for the docs site (#13)

### CI

- **release:** Log in to GHCR with Docker for the chart attestation (#15)

## [0.2.1](https://github.com/mschultheis/ezDash/releases/tag/v0.2.1) - 2026-12-10

The container image and the Helm chart 0.2.1 were published, but the
GitHub release with binaries failed; use 0.2.2.

### Bug fixes

- **version:** Report the plain SemVer version without the tag's v (#8)
- **devtools:** Bound the fake Netdata allocation explicitly (#9)

### Documentation

- Add the OpenSSF Best Practices badge (#11)

### Build

- **deps:** Bump golang.org/x/crypto from 0.57.0 to 0.60.0 (#1)

### CI

- OpenSSF Scorecard workflow and badge (#10)
- Pin dependencies, sign release provenance and fuzz weekly (#12)

## [0.2.0](https://github.com/mschultheis/ezDash/releases/tag/v0.2.0) - 2026-12-10

### Features

- Integration catalog with Docker and Kubernetes discovery (#7)

## [0.1.1](https://github.com/mschultheis/ezDash/releases/tag/v0.1.1) - 2026-12-09

### Features

- **deploy:** Helm chart, published as OCI chart on GHCR (#4)

### Documentation

- **integrations:** One page per integration in the docs menu
- **examples:** Generic demo data in the dev dashboard
- Screenshots and kiosk GIF with generic demo data
- **readme:** Lean start page with names, links and health dots

### CI

- Golangci-lint as its own workflow, badge replaces Go Report Card
- Run the PR title check on pull_request (#3)
- Upload Go coverage to Codecov (#5)
- **deps:** Hold TypeScript at 6 until svelte-check supports 7 (#6)

## [0.1.0](https://github.com/mschultheis/ezDash/releases/tag/v0.1.0) - 2026-12-09

### Features

- **config:** Load and validate ezdash YAML
- **secrets:** Restricted secret references and redaction
- **config:** Seed on first start, live reload keeps last good config
- **source:** Prometheus instant and range queries
- **check:** Http and tcp reachability checks
- **engine:** Polling, dedup, thresholds and live tile state
- **engine:** Aligned range queries for graphs
- **theme:** Graphite theme tokens as CSS variables
- **server:** API, SSE stream, theme and static serving
- **web:** API client, resilient live stream, unit formatting
- **web:** Bento grid, tiles, graphs and PWA shell
- **config:** Auth settings and degraded store open
- **auth:** Proxy header and session cookie identity
- **auth:** Login endpoints, access gate, csrf and rate limit
- **auth:** Acknowledged no-auth mode hides the banner
- **schema:** JSON schema for config files
- **editor:** Versioned config writes with history and secret guard
- **editor:** Comment-preserving node splice for tiles and sources
- **editor:** HTTP API for tiles, sources, files and history
- **config:** Http and script sources, history settings, list widget
- **source:** Rich query results and shared fetches
- **jsonpath:** Small path language with filters, names and aggregates
- **source:** Http JSON source
- **source:** Script source with versioned output and resource limits
- **history:** Embedded crash-safe history store with downsampling
- **engine:** Rich results, history recording and ranges, list rows
- Wire history store and new sources; alpine runtime with tini, curl, jq
- **web:** List widget, text values and source messages
- **dev:** Http, script and list examples with fake JSON API
- **config:** Zabbix/netdata source types and secret-only token
- **source:** Shared HTTP helper for API sources
- **source:** Zabbix JSON-RPC client with instant item values
- **source:** Zabbix history and trends as step-aligned series
- **source:** Netdata v1 data API, instant and range
- **dev:** Register zabbix/netdata, fake servers and dev page
- **config:** Versioned widget templates with params
- **templates:** Netdata-host and zabbix-host examples, docs
- **editor,schema:** Cover M2/M3 sources, templates and list widget
- **web:** Login view, user menu, proxy session expiry reload
- **web:** Edit mode with schema forms, drag and drop and resize
- **web:** Sources, raw files, history and conflict views
- **theme:** Versioned theme format, daylight theme, light/dark pair, custom.css
- **web:** Theme tokens everywhere, live theme reload, theme via URL, 44px touch targets
- **config:** Mobile tile options, keywords, kiosk profiles, web search URL
- **web:** Compact iPhone layout, mobile tile options, shrinking header
- **web:** Tile detail view with range picker
- **web:** Header search with slash shortcut and web search fallback
- **pwa:** Service worker app shell, offline last view, resume on foreground
- **auth:** Kiosk tokens as viewer sign-in
- **web:** Kiosk view for rack displays
- **editor:** Create and revoke kiosk tokens
- **metrics:** Stdlib registry with Prometheus text exposition
- **metrics:** Source, script, history, login and reload metrics
- **server:** /metrics endpoint with access setting and optional listener
- **log:** JSON/text format, level, redacting handler, secret leak test
- **auth:** Separate trusted_proxies from header login; warn on trust-all
- **templates:** Http fields, when:, secrets only to the user's URL
- **templates:** Argo CD, Grafana alerts, Home Assistant, UniFi
- **templates:** Longhorn, Technitium, Tailscale, nfSensei, MikroTik, FRITZ!Box
- **examples:** Homelab acceptance config and ezdash check
- **i18n:** English and German UI with Paraglide JS
- **link:** Link tiles with a check show a status dot
- **cli:** Ezdash version, stamped into release builds

### Bug fixes

- **secrets:** Never echo raw input, harden Redact
- **config:** Seed only regular yaml files
- **source:** No redirects, preserve base query, per-value redaction
- **engine:** Values always a JSON array, deep-copy snapshots
- **engine:** Bounded range cache, epoch-aligned windows
- **web:** Readable compact labels, safe hrefs, 24h axis
- **prometheus:** Hide host and query in transport errors
- **graphs:** Follow range result columns, show empty and error states
- **config:** Push failed live reloads to open dashboards
- **format:** Carry rounding into the next unit, use the UI locale
- **config:** Reject stat tiles with more than 3 values
- **auth:** Tighten key file permissions, dummy-compare invalid hashes
- **auth:** Reserve login rate-limit slot before password check
- **schema:** Null as absent, ECMA-safe href pattern, check shown for all widgets
- **editor:** Refuse !!binary and multi-doc YAML, scrub quoted values, monotonic history ids
- **editor:** Refuse unsafe splices, anchors and multi-doc; exact block ends
- **jsonpath:** Nil on aggregate overflow, decimal-only numeric strings
- **jsonpath:** Limit overflow guard to sum and avg
- **source:** Kill script process group after every run, redact stderr before cutting
- **history:** Drop future points, skip unchanged and oversized writes
- Writable /tmp in k8s manifest, flush history on all exit paths, reload test
- **web:** Key list rows by index, label status dots
- History bounds, source panic recovery, http redaction tests
- **engine:** Recover panics in range queries
- **dev:** Fakenetdata percentage relative to all chart dimensions
- **config:** Check template format version before strict decode
- **config:** Templates may not inject secrets on their own
- **config:** Template param and error polish
- **sources:** Readable labels for multi-series results
- **zabbix:** Prefix HTTP status errors, skip non-numeric wildcard items
- **config:** Reject secret references assembled via substitution
- **editor,schema:** Task 13 rulings: param value types, no script env check
- **config,schema:** Templates cannot define script sources
- **web:** Reload guard, login back button, stream reconnect on auth change
- **web:** No auto reload without sessionStorage, show session expired notice
- **web:** No tile switch while the tile editor is open, edit-mode minor fixes
- **web:** Open the tile editor only with a loaded schema
- **editor:** Script lock on the loader's result, core YAML tags only, validate with real widgets/
- **auth:** Secure cookie from TLS, X-Forwarded-Proto or https Origin; fix proxy docs
- Warn when auth settings have no sign-in method; banner text without valid config
- **auth:** Session renewal keeps the Secure flag
- **theme:** Per-theme log dedup, shared theme loader, server route tests
- **web:** Fixed spacing scale for controls, 44px link targets, theme reload hardening
- Multi-series status, grid key with size, unsaved prompt on done, line-ending-only diffs
- **web:** Header shrink hysteresis, no scroll anchoring on phones
- **web:** Detail history entry survives remounts, focus trap, range reset
- **web:** Show phone-hidden search hits, 16px inputs on coarse pointers, search polish
- **pwa:** Clear offline cache on identity change, reload offline view on live, clear race, precache shell assets
- **auth:** Kiosk sign-in keeps password failures, tighten store perms
- **web:** Kiosk keeps the query, defers error jumps, releases wake lock
- **log:** Close redaction gaps, assert each leak path
- **templates:** No insecure_tls with secrets, ASCII host compare
- **templates:** Home-assistant max 3 entities, missing-token tests
- **templates:** Count thresholds fire at 1; check test hardening
- **ops:** Final review wave
- **m5:** Theme override without logging, check validates themes, kiosk failure metric
- **auth:** Kiosk logout, config error and malformed store hardening
- **web:** Kiosk token confirm, long press, wake lock, token panel, search box
- **kiosk:** Token decision exchanges for kiosk identities and waits for me
- **pwa:** Opaque status bar so iOS does not blur the sticky header
- **zabbix:** Widen range buckets for items polled slower than the step

### Documentation

- Secret file refs, bind-mount uid, thresholds, icons, stat limit
- Authentication, editor, history and schema
- Theming, kiosk and mobile guides; dev examples
- Fix theming, mobile and kiosk details
- **deploy:** Metrics port, log format, data volume; operations guide
- Rewrite README, add getting started, configuration, source and development guides
- Logo, screenshots and kiosk GIF in README and docs
- Contributing guide, code of conduct, security policy and templates
- Publish the docs to GitHub Pages with Zensical
- **readme:** Badges, AI setup prompt, release image tags and contributing
- Changelog generated from Conventional Commits
- Update changelog

### Build

- Container image, deployment examples, README

### CI

- GitHub Actions for tests, lint, images, releases, CodeQL and secret scans
- **release:** Build Unix binaries only

