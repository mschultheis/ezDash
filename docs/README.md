# ezDash documentation

Start with [Getting started](getting-started.md), then read
[Configuration](configuration.md). Everything else is reference material you
open when you need it.

## Using ezDash

- [Getting started](getting-started.md): Docker, Compose, Kubernetes, the first start
- [Configuration](configuration.md): the three YAML files, pages, groups, tiles, widgets, sizes, secrets
- [Authentication and editor](auth-and-editor.md): proxy headers, built-in login, roles, editing, rollback, JSON schema
- [Mobile, search and offline](mobile.md): compact phone view, `mobile:` per tile, `keywords:`, PWA
- [Kiosk](kiosk.md): rack and wall displays, profiles, kiosk tokens, touch operation
- [Theming](theming.md): built-in themes, theme files, `custom.css`

## Data

- Sources: [Prometheus / VictoriaMetrics](sources/prometheus.md),
  [Zabbix](sources/zabbix.md), [Netdata](sources/netdata.md),
  [HTTP / JSON](sources/http.md), [Script](sources/script.md)
- [JSONPath subset](sources/jsonpath.md) used by the `http` source
- [`list` widget](widgets/list.md)
- [Widget templates](widget-templates.md): reusable tiles with parameters
- [Integrations](integrations.md): built-in templates for Argo CD, Home Assistant, UniFi, Longhorn and more
- [History](history.md): the on-disk time-series store behind graphs

## Running and developing

- [Operations](operations.md): environment variables, metrics, logs, proxies, volumes
- [Development](development.md): local setup, `just` targets, code layout, tests

## Design records

- [`superpowers/specs`](superpowers/specs): the design spec (written in German)
- [`superpowers/plans`](superpowers/plans): the implementation plans of milestones M1–M5
- [`mockups`](mockups): HTML mockups made during design
