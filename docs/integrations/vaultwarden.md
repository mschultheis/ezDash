# Vaultwarden

Template: `vaultwarden` · [All integrations](index.md)

Shows the Vaultwarden version and the server time reported by the liveness
endpoint (a `list` tile). The tile's default check is `GET /alive`. It needs
no token and never uses the admin token.

- Params: `url` (required), `title`.
- Requests (all `GET`, no authentication): `/api/version` (the Vaultwarden version as a JSON string) and
  `/alive`. `/alive` also touches the database, so a 5xx there means the
  database is unreachable; its body is a JSON string holding the server time.
- Nothing about vaults, users or organizations is read: that needs the admin
  token or a user session, which this template deliberately does not use.
- Verification: `source`. The routes and their answers come from
  `src/api/web.rs` (`/alive`) and `src/api/core/mod.rs` (`/api/version`) in
  https://github.com/dani-garcia/vaultwarden, checked 2026-12-10. The fixtures
  are written from that source, not from a server.

```yaml
- template: vaultwarden
  params:
    url: https://vault.home.example
```
