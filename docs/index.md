---
title: ezDash – a small, self-hosted dashboard for homelabs
description: Live tiles for your homelab from Prometheus, Zabbix, Netdata, JSON APIs and scripts. One Go binary, no database, YAML config with a built-in editor.
hide:
  - navigation
  - toc
  - path
  - footer
---

<div class="ez-hero" markdown>

<div class="ez-hero__text" markdown>

<div class="ez-hero__logo"><img src="images/logo.svg" alt="">ezDash</div>

# Your homelab at a glance

ezDash is a small, self-hosted dashboard. It shows live tiles – numbers,
sparklines, graphs, up/down checks, lists and links – from
Prometheus/VictoriaMetrics, Zabbix, Netdata, any JSON API or your own scripts.

One Go binary, no database, a few tens of megabytes of RAM. Three readable
YAML files, edited by hand or in the browser.

[Get started](getting-started.md){ .md-button .md-button--primary }
[View on GitHub](https://github.com/mschultheis/ezDash){ .md-button }

</div>

<div class="ez-hero__shot">
<video class="ez-only-light" autoplay muted loop playsinline preload="metadata" poster="images/dashboard-light.png" aria-label="ezDash dashboard with live graphs, light theme">
<source src="images/dashboard-light.mp4" type="video/mp4">
</video>
<video class="ez-only-dark" autoplay muted loop playsinline preload="metadata" poster="images/dashboard-dark.png" aria-label="ezDash dashboard with live graphs, dark theme">
<source src="images/dashboard-dark.mp4" type="video/mp4">
</video>
</div>

</div>

<div class="ez-install" markdown>

```sh
docker run -d --name ezdash -p 8080:8080 -v ezdash:/config ghcr.io/mschultheis/ezdash:latest
```

Open <http://localhost:8080>: ezDash writes an example config on the first
start and picks up every change live.

</div>

## Why ezDash

<div class="ez-grid" markdown>

<div class="ez-card" markdown>
### Lean or detailed
A plain start page with names, links and health dots, a full monitoring
dashboard, or both on separate pages.
</div>

<div class="ez-card" markdown>
### Live data, kept
Updates over Server-Sent Events, and a built-in history store, so graphs
survive restarts – even for sources without their own history.
</div>

<div class="ez-card" markdown>
### 45+ integrations
Ready-made tiles for Proxmox, Home Assistant, Argo CD, UniFi, Jellyfin,
Pi-hole, Traefik, TrueNAS and more – or [write your own](integrations/custom.md).
</div>

<div class="ez-card" markdown>
### Discovery
Tiles from Docker labels and Kubernetes annotations, with the container's or
Service's own health as status.
</div>

<div class="ez-card" markdown>
### Editor in the browser
Edit tiles, sources and files with validation, secret checks and a version
history with rollback.
</div>

<div class="ez-card" markdown>
### Secure by default
Secrets only by reference and never sent to the browser. Sign-in with
OpenID Connect, proxy headers or a built-in login; keyless OAuth2 for
sources. Non-root container with a read-only root filesystem.
</div>

</div>

## Made for every screen

<div class="ez-views" markdown>

<figure markdown>
![Compact view on a phone](images/mobile.png){ loading=lazy }
<figcaption>Phone view, installable as a PWA with offline support</figcaption>
</figure>

<figure markdown>
![Kiosk rotating on a rack display](images/kiosk.gif){ loading=lazy }
<figcaption>Kiosk mode for 7.8″ and 10.1″ rack and wall displays</figcaption>
</figure>

<figure markdown>
![Lean page with links and health dots](images/dashboard-lean.png){ loading=lazy }
<figcaption>A lean start page: name, link and a green or red dot</figcaption>
</figure>

</div>

## Run it your way

=== "Docker"

    ```sh
    docker run -d --name ezdash -p 8080:8080 -v ezdash:/config ghcr.io/mschultheis/ezdash:latest
    ```

=== "Docker Compose"

    ```sh
    curl -O https://raw.githubusercontent.com/mschultheis/ezDash/main/deploy/compose.yaml
    docker compose up -d
    ```

=== "Helm"

    ```sh
    helm install ezdash oci://ghcr.io/mschultheis/charts/ezdash -n ezdash --create-namespace
    ```

=== "kustomize"

    ```sh
    kubectl apply -k "https://github.com/mschultheis/ezDash//deploy/kubernetes?ref=main"
    ```

Images for amd64 and arm64, binaries for Linux and macOS, all with signed
build provenance. See [Getting started](getting-started.md) for the details.

## Open and trustworthy

<div class="ez-trust" markdown>

[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/17987/badge)](https://www.bestpractices.dev/projects/17987)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/mschultheis/ezDash/badge)](https://scorecard.dev/viewer/?uri=github.com/mschultheis/ezDash)
[![Coverage](https://codecov.io/gh/mschultheis/ezDash/branch/main/graph/badge.svg)](https://codecov.io/gh/mschultheis/ezDash)
[![License: Apache 2.0](https://img.shields.io/github/license/mschultheis/ezDash?color=blue)](https://github.com/mschultheis/ezDash/blob/main/LICENSE)

</div>

Apache-2.0 licensed, developed in the open on GitHub. Contributions,
[integration requests](https://github.com/mschultheis/ezDash/issues/new/choose)
and questions in [Discussions](https://github.com/mschultheis/ezDash/discussions)
are welcome.

[Read the documentation](overview.md){ .md-button .md-button--primary }
[Contribute](https://github.com/mschultheis/ezDash/blob/main/CONTRIBUTING.md){ .md-button }
