# Komodo

Template: `komodo` · [All integrations](index.md)

Shows healthy and unhealthy servers and running and unhealthy stacks of
[Komodo](https://komo.do) (a `list` tile). Unhealthy servers turn red at 1,
unhealthy stacks to warning at 1.

- Params: `url` (required, the Komodo Core URL), `api_key` and
  `api_secret` (both required, secret), `title`.
- API key: Komodo sends a key and a secret as `X-Api-Key` and
  `X-Api-Secret`. A key acts as its user and has no scopes. For least
  privilege, create a **service user** (admin only) or a non-admin user, give
  it **Read** on the resources to show (for example through a user group with
  Read on all servers and stacks), and create the key for that user. The
  summaries count only the resources that user can read.
- Requests: `POST /read/GetServersSummary` (`healthy`, `unhealthy`) and
  `POST /read/GetStacksSummary` (`running`, `unhealthy`), each with the
  body `{}`. Komodo's read API takes only `POST`. Servers whose Periphery
  version differs from Core count as `warning`, not as healthy; stacks that
  are restarting, dead or being created count as unhealthy.
- Icon: none is bundled; the dashboard-icons SVG only wraps a large raster
  image.
- Source: [Komodo API docs](https://komo.do/docs/ecosystem/api) and
  [permissioning](https://komo.do/docs/configuration/permissioning), and the
  source at v2.3.4 (`bin/core/src/api/read/`, response structs in
  `client/core/rs/src/api/read/`), read 2026-12-11.
- Verification: `source` (`meta.verified`): written from the documentation and
  the source code and tested against fixtures shaped like the answers the code
  produces; not yet run against a live service. Reports from real
  installations are welcome.

```yaml
- template: komodo
  params:
    url: https://komodo.home.example
    api_key: ${EZDASH_SECRET_KOMODO_KEY}
    api_secret: ${EZDASH_SECRET_KOMODO_SECRET}
```
