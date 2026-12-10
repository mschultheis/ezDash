# UniFi Network

Template: `unifi` · [All integrations](index.md)

Shows WAN status, the number of wired (LAN) and wireless (WLAN) clients and the
number of adopted devices (a `list` tile).

- Params: `url` (required), `key` (required, secret), `site` (default
  `default`), `title`.
- Key: create an API key in the console (Integrations, "Create New API Key");
  it is sent as the `X-API-KEY` header. Keys are read-write for the Network
  application, so keep them secret.
- Request: `GET /api/s/<site>/stat/health` (`wan`, `lan`, `wlan` subsystems).
  `Devices` sums `num_adopted` over all subsystems.
- UniFi OS consoles (UDM, UCG, Cloud Key Gen2+) serve the Network application
  below `/proxy/network`: put it into `url`, e.g.
  `https://unifi.example.com/proxy/network`. Classic controller software uses
  the plain base URL.
- Self-signed certificates: a template source that carries a secret may not
  turn off certificate checks, so the template cannot offer that. Define a plain
  `http` source in `sources.yaml` with `insecure_tls: true` and build the tile
  yourself:

  ```yaml
  # sources.yaml
  sources:
    unifi:
      type: http
      url: https://192.168.1.1/proxy/network
      insecure_tls: true
      headers:
        X-API-KEY: ${EZDASH_SECRET_UNIFI}
  ```

  Better: import the controller's CA certificate so verification can stay on.
- Source: UniFi API client docs (Context7 `/art-of-wifi/unifi-api-client`:
  `X-API-KEY` header, `/proxy/network` prefix, `/api/s/{site}/stat/health`),
  checked 2026-12-08. `stat/health` is not part of Ubiquiti's official
  documented API and its fields may change between Network versions.
- Verification: `live` (`meta.verified`), against UniFi Network 10.6.109 (UniFi OS, access points only), 2026-12-10.
- Without a UniFi gateway or switch the controller reports the `wan` and
  `lan` subsystems as `unknown` with no user count, so WAN and LAN users show
  as unknown; WLAN users and Devices still work.

```yaml
- template: unifi
  params:
    url: https://unifi.example.com/proxy/network
    key: ${EZDASH_SECRET_UNIFI}
```
