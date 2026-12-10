# nfSensei REST

Template: `nfsensei` · [All integrations](index.md)

Version, CPU, RAM and first gateway status of an nfSensei firewall (a `list`
tile). **The response field names are unverified**: the OpenAPI document of
nfSensei needs an API key, so the defaults are guesses.

- Params: `url` (required), `key` (required, secret), `title`, and four
  complete queries (path, space, jsonpath) you can override once you have seen
  the real responses:

  | Param | Default |
  | --- | --- |
  | `version_query` | `/api/v1/system/info $.version` |
  | `cpu_query` | `/api/v1/system/stats $.cpu_percent` |
  | `ram_query` | `/api/v1/system/stats $.memory_percent` |
  | `gateway_query` | `/api/v1/gateways $.gateways[*].status` |

- Key: Settings, API Keys; sent as the `X-API-Key` header. The endpoints
  (`/api/v1/system/info`, `/api/v1/system/stats`, `/api/v1/gateways`) were
  taken from the web UI; the header from its API explorer.
- nfSensei also offers a Prometheus exporter (default port 9100, scraper
  bearer token); that is not covered by this template.
- Without an API key use `nfsensei-probes` below.
- Verification: `docs` (`meta.verified`); see Source above.

```yaml
- template: nfsensei
  params:
    url: https://192.0.2.1
    key: ${EZDASH_SECRET_NFSENSEI}
    cpu_query: "/api/v1/system/stats $.cpu.usage"   # once the real name is known
```
