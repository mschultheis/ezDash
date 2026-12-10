# Portainer

Template: `portainer` · [All integrations](index.md)

Shows the number of environments and the total, running and stopped containers
of one Docker environment of Portainer (a `list` tile).

- Params: `url` (required, port 9443 over https or 9000 over http), `token`
  (required, secret), `environment` (id of the Docker environment, default
  `1`), `title`.
- Authentication: the `X-API-Key` header with an access token (My account,
  Access tokens). A token has the rights of the user that created it. Portainer
  has no read-only token scope, so create a dedicated user and give it
  read-only access to the environment (Portainer Business) or accept that
  Community Edition users can manage the environment they can see; keep the
  token in a secret.
- Requests (all `GET`): `/api/endpoints` (the number of entries is the number
  of environments) and `/api/endpoints/<environment>/docker/containers/json?all=1`
  (the Docker engine's container list proxied by Portainer; `State` is
  `running` or `exited` and counted per state). The list is the full Docker
  answer, so it grows with the number of containers.
- Verification: `docs`. The header and the token procedure follow
  https://docs.portainer.io/api/access, the proxy path the Homepage project's
  Portainer widget (`src/widgets/portainer`) and the Docker Engine API
  container list, checked 2026-12-10. The fixtures are written from those
  sources, not from a server.

```yaml
- template: portainer
  params:
    url: https://portainer.home.example:9443
    token: ${EZDASH_SECRET_PORTAINER}
    environment: "2"
```
