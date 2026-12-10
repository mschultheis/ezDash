# Paperless-ngx

Template: `paperless` · [All integrations](index.md)

Shows the number of documents, documents in the inbox, tags and correspondents
of a Paperless-ngx instance (a `list` tile).

- Params: `url` (required, usually port 8000), `token` (required, secret),
  `title`.
- Authentication: `Authorization: Token <token>` with the token from My
  Profile, API Auth Token. The counts are what that user may see, so a
  dedicated user with view-only permissions on documents, tags and
  correspondents is the least-privilege choice (the token itself still
  inherits all rights of that user).
- Requests (all `GET`, each transfers at most one record): `/api/documents/?page_size=1`,
  `/api/documents/?is_in_inbox=true&page_size=1`, `/api/tags/?page_size=1` and
  `/api/correspondents/?page_size=1`; the value is the `count` field of the
  paginated answer.
- Verification: `docs`. The token header and the paginated `count` follow the
  Paperless-ngx REST API documentation (https://docs.paperless-ngx.com/api/),
  checked 2026-12-10. The `is_in_inbox` filter only honours the literal `true` or `false`. The fixtures are written from the documented shapes, not from an
  instance.

```yaml
- template: paperless
  params:
    url: http://paperless.home.example:8000
    token: ${EZDASH_SECRET_PAPERLESS}
```
