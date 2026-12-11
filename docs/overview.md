# ezDash documentation

Start with [Getting started](getting-started.md), then read
[Configuration](configuration.md). Everything else is reference material you
open when you need it.

## Using ezDash

- [Getting started](getting-started.md): Docker, Compose, Kubernetes, the first start
- [Configuration](configuration.md): the three YAML files, pages, groups, tiles, widgets, sizes, secrets
- [Authentication and editor](auth-and-editor.md): OpenID Connect (authentik, Keycloak, …), proxy headers, built-in login, roles, editing, rollback, JSON schema
- [Mobile, search and offline](mobile.md): compact phone view, `mobile:` per tile, `keywords:`, PWA
- [Kiosk](kiosk.md): rack and wall displays, profiles, kiosk tokens, touch operation
- [Theming](theming.md): built-in themes, theme files, `custom.css`, icons

## Data

- Sources: [Prometheus / VictoriaMetrics](sources/prometheus.md),
  [Zabbix](sources/zabbix.md), [Netdata](sources/netdata.md),
  [InfluxDB](sources/influxdb.md),
  [HTTP / JSON](sources/http.md), [Script](sources/script.md)
- [OAuth2 and workload identity](sources/oauth2.md): IdP tokens for `http` and `influxdb` sources, keyless on Kubernetes
- [JSONPath subset](sources/jsonpath.md) used by the `http` source
- [`list` widget](widgets/list.md)
- [Widget templates](widget-templates.md): reusable tiles with parameters
- [Integrations](integrations/index.md): ready-made tiles for Proxmox, Jellyfin, Pi-hole, Argo CD, Home Assistant, UniFi and more; [write your own](integrations/custom.md)
- [Discovery](discovery.md): tiles from Docker labels and Kubernetes annotations, with container and Service health
- [History](history.md): the on-disk time-series store behind graphs

## Running and developing

- [Operations](operations.md): environment variables, metrics, logs, proxies, volumes
- [Development](development.md): local setup, `just` targets, code layout, tests
