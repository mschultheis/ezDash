# Authentication and editor

ezDash has two roles: **viewer** (sees the dashboard) and **editor** (also changes the configuration in the browser). Authentication is configured in the `auth` section of `ezdash.yaml`. Without a sign-in method everybody is a viewer and editing is locked.

## Settings

```yaml
auth:
  # mode: none            # no sign-in on purpose; hides the "no auth" banner (see below)
  proxy:                  # identity headers from a reverse proxy
    trusted: [172.18.0.0/16]   # required: CIDRs of the proxies (IPv4 or IPv6)
    user_header: Remote-User   # default Remote-User
    groups_header: Remote-Groups   # default Remote-Groups, comma separated
  trusted_proxies: [172.18.0.0/16]   # optional: peers whose X-Forwarded-For is believed (defaults to proxy.trusted)
  login:                  # built-in single account
    username: admin       # default admin
    password_hash: ${EZDASH_SECRET_ADMIN_HASH}   # required, must be a secret reference
    session: 720h         # default 720h (30 days)
  oidc:                   # native OpenID Connect sign-in (see below)
    issuer: https://auth.example.com/application/o/ezdash/
    client_id: ezdash
    client_secret: ${EZDASH_SECRET_OIDC_CLIENT}   # secret reference; omit for a public client
  editors:                # who may edit; everybody else signed in is a viewer
    users: [alice]
    groups: [ops]
  public_view: false      # true: anonymous visitors may view (never edit)
```

- **Warning:** a `proxy` section always turns on header login, with the default header names `Remote-User` and `Remote-Groups` if none are set. Every proxy listed in `proxy.trusted` must strip or overwrite these identity headers on incoming client requests (an authenticating proxy such as oauth2-proxy, Authelia or Authentik does; a plain Traefik, Caddy or nginx forwards them unchanged). Otherwise any client can send `Remote-User: <editor>` and is signed in as that user. Only list a proxy there if it does the sign-in.
- Two separate lists decide what ezDash believes from a peer. `auth.proxy.trusted`: peers whose identity headers sign users in. `auth.trusted_proxies`: peers whose `X-Forwarded-For` is believed, which gives the client IP for the login rate limit. If `trusted_proxies` is not set it defaults to `proxy.trusted` (a proxy that injects identity headers is also trusted to forward the client IP; the reverse is not implied). An explicit `trusted_proxies: []` trusts no forwarded IP. `trusted_proxies` also works without a `proxy` section, so a plain, non-authenticating proxy can be listed there without enabling header login.
- A prefix of length 0 (`0.0.0.0/0`, `::/0`) in either list means every client is trusted; ezDash logs a warning at start and on reload. IPv4-mapped prefixes (`::ffff:10.0.0.0/104`) are stored as plain IPv4 (`10.0.0.0/8`).
- `proxy`, `login` and `oidc` can be combined. A request from a trusted proxy with a user header is identified by the proxy; otherwise the session cookie counts (from `login` or `oidc`).
- Every account signed in with `login` is an editor. `editors.users` and `editors.groups` apply to proxy and OIDC identities.
- With a sign-in method set and `public_view: false`, anonymous visitors see only the login page (API calls answer 401).
- `mode: none` cannot be combined with `proxy`, `login` or `oidc`; any other `mode` value is an error.
- `public_view` and `editors` have no effect without `proxy`, `login` or `oidc`; ezDash logs a warning at start and on reload in that case.

## Choosing and combining methods

| Method | Use it when | Editors from |
| --- | --- | --- |
| [`oidc`](#openid-connect) | you run an identity provider (authentik, Keycloak, Authelia, …) and want ezDash to do the sign-in itself | `editors.users` / `editors.groups`, groups from the token |
| [`proxy`](#reverse-proxy) | an authenticating proxy already gates the host for every request | `editors.users` / `editors.groups`, groups from a header |
| [`login`](#built-in-login) | one person, no identity provider, or a fallback account | every `login` account is an editor |
| [`mode: none`](#no-authentication) | the network itself is the access control (home LAN, VPN) | nobody, editing is locked |

ezDash identifies each request in this order and stops at the first match:

1. **Proxy headers:** the request comes from a peer in `proxy.trusted` and carries the user header. The session cookie is not looked at.
2. **Session cookie** `ezdash_session`, set by `login` or by the OIDC callback.
3. **Kiosk cookie** (see [Kiosk](kiosk.md)).
4. **Anonymous:** a viewer with `public_view: true`, otherwise only the login page.

What follows from this:

- **OIDC and a forward-auth gate on the same host** do not add up. Behind the gate every request already carries the proxy's identity, so the **Sign in with …** button is never needed, and signing out of ezDash does not end the proxy's session. Use one of the two per host.
- **Moving from a forward-auth gate to native OIDC:** add `auth.oidc`, then remove the gate middleware from the route **and** the `auth.proxy` section in the same change. Without the gate, a plain Traefik forwards client-sent `Remote-User` headers unchanged, so a leftover `proxy.trusted` entry would let anyone sign in as any user. If you still need the client IP for the login rate limit, keep the proxy in `auth.trusted_proxies` only.
- **OIDC plus `login`** is a sensible pair: the identity provider for everyday use, the built-in account as a break-glass editor if the provider is down. The login page then shows both.
- `editors` is shared: a group name in `editors.groups` matches proxy groups and OIDC groups alike, so the same `ezdash-admins` group works before and after a migration.

!!! info "Sign-in is not source authentication"
    `auth.oidc` signs **people** into ezDash. The [`oauth2` block of a source](sources/oauth2.md) lets **ezDash itself** fetch an access token (client credentials or keyless workload identity) to query another API. Both can use the same identity provider, but they are separate clients there: one with the *authorization code* grant for the sign-in, one with *client credentials* (or federated service account tokens) for the sources. The signed-in user's token is never passed on to sources.

## Built-in login

Create the hash (bcrypt, cost 12; the password is read from stdin and not echoed; max 72 bytes):

```sh
printf '%s\n' 'my password' | ezdash hash-password
```

Pass the hash as a secret, never in the YAML itself (a plaintext value is rejected on load and by the editor):

```yaml
auth:
  login:
    password_hash: ${EZDASH_SECRET_ADMIN_HASH}      # environment variable
    # password_hash: ${file:/secrets/admin_hash}    # or a file in the secrets directory
```

The hash contains `$` characters: in a Compose file write them as `$$`, in a shell single-quote them. Changing the hash or username signs everybody out.

- **Cookie:** `ezdash_session`, `HttpOnly`, `SameSite=Lax`, path `/`. It carries a signature over user, expiry and the password hash; renewed when less than half of its lifetime is left. Shortening `session` also applies to existing cookies.
- **HTTPS:** the cookie gets `Secure` when the request came in over TLS, when it carries `X-Forwarded-Proto: https`, or when its `Origin` has the scheme `https` (the login request always sends `Origin`). These hints count from any client, trusted proxy or not: a forged hint can only add `Secure`. So behind a TLS-terminating proxy (Traefik, Caddy, nginx) the flag is set without any proxy settings in ezDash; do **not** add the proxy to `proxy.trusted` for this (`trusted_proxies` is only for the client IP). Plain HTTP works but is only sensible on a trusted network.
- **Session key:** `<config-dir>/.ezdash/session.key` (32 random bytes, created on first start with mode `0600`). Keep it on the persistent volume, otherwise sessions end at every restart. Deleting it signs everybody out.
- **Rate limit:** 5 failed logins per client IP in 15 minutes, and 30 login attempts per minute in total; beyond that the login answers 429 with `Retry-After`. The client IP is the last `X-Forwarded-For` entry when the request comes from a peer in `trusted_proxies`, else the peer address (so behind a plain, non-authenticating proxy all clients share the proxy's address until you list it in `auth.trusted_proxies`; do not list it in `proxy.trusted`).
- **CSRF:** every state-changing `/api/` request must be JSON (`application/json`, at most 1 MiB), must not be cross-origin or `Sec-Fetch-Site: cross-site`, and needs the `X-CSRF-Token` header from `GET /api/auth/me` (the web UI does this).

## OpenID Connect

ezDash can sign users in directly at an OpenID Connect provider (authentik, Keycloak, Authelia, WSO2 Identity Server, …), without a forward-auth proxy. The login page then shows a **Sign in with …** button; it can sit next to the built-in login form, and a `proxy` section keeps working as well (see [Choosing and combining methods](#choosing-and-combining-methods) for which one wins).

```yaml
auth:
  oidc:
    issuer: https://auth.example.com/application/o/ezdash/   # required; discovery at <issuer>/.well-known/openid-configuration
    client_id: ezdash                                       # required
    client_secret: ${EZDASH_SECRET_OIDC_CLIENT}             # secret reference (or ${file:...}); omit for a public client
    # redirect_url: https://dash.example.com/api/auth/oidc/callback   # default: derived from the request
    # scopes: [openid, profile, email, groups]              # default; must contain openid
    # username_claim: preferred_username                    # default
    # groups_claim: groups                                  # default; a dotted path reaches nested claims (realm_access.roles)
    # button_label: authentik                               # "Sign in with authentik"
    # session: 24h                                          # default 24h
    # provider_logout: false                                # true: signing out also ends the session at the provider
    # post_logout_redirect_url: https://dash.example.com/   # where the provider sends the browser after that
  editors:
    groups: [ezdash-admins]
```

Register ezDash at the provider as a confidential (or public) web client with the **authorization code** grant and this redirect URI:

```text
https://dash.example.com/api/auth/oidc/callback
```

- **Flow:** authorization code with PKCE (`S256`), `state` and `nonce`. The ID token is checked for its signature (keys from the provider's JWKS), `iss`, `aud` (must contain `client_id`), `exp` and the nonce. State, nonce and PKCE verifier live in a signed cookie `ezdash_oidc` (path `/api/auth/oidc/`, `HttpOnly`, `SameSite=Lax`, 10 minutes, `Secure` like the session cookie), which is deleted on the callback. A callback from another browser or after 10 minutes is refused.
- **Identity:** the user name comes from `username_claim`, the groups from `groups_claim` (a JSON array of strings, or one comma-separated string). If the ID token lacks either claim, ezDash asks the provider's userinfo endpoint and merges what is missing (the userinfo `sub` must match). Without a user name the sign-in fails.
- **Roles:** `editors.users` and `editors.groups` decide per request, like for proxy identities, so changing `editors` applies to existing sessions. Changing groups at the provider applies at the next sign-in.
- **Session:** after the callback ezDash sets the usual `ezdash_session` cookie (see [Built-in login](#built-in-login) for flags, `Secure` and the session key). It carries user, groups and expiry under the signature, so groups cannot be edited in the browser. It is not renewed: after `session` the user signs in again (usually one click, as the provider still has a session). Changing `issuer` or `client_id` signs every OIDC user out. When the groups do not fit into one cookie (about 3.8 KB), only the groups named in `editors.groups` are kept.
- **Sign-out** deletes the session cookie. With `provider_logout: true` the browser is then sent to the provider's `end_session_endpoint` with `client_id`, `id_token_hint` and `post_logout_redirect_uri` (default: the dashboard URL), which must be registered at the provider as a post-logout redirect URI. For the hint, ezDash keeps the ID token from the sign-in in a second cookie `ezdash_oidc_hint` (`HttpOnly`, `SameSite=Strict`, sent only to `/api/auth/logout`, set only with `provider_logout: true`). Without it (for example an ID token too large for a cookie) the post-logout redirect is left out, because providers such as authentik refuse it without a hint; the provider then shows its own signed-out page.
- **Redirect URL:** without `redirect_url` it is built from the request: `https` when the request came in over TLS or with `X-Forwarded-Proto: https`, the `Host` header and `/api/auth/oidc/callback`. Set `redirect_url` if the dashboard is served under a path prefix or the proxy rewrites `Host`; after sign-in the browser goes to the part of `redirect_url` before `/api/auth/oidc/callback`.
- **Transport:** `issuer` must use `https` (plain `http` only for `localhost`/loopback, for testing). A provider with a private CA needs that CA in the container's trust store (for example `SSL_CERT_FILE`).
- **Rate limit and errors:** a callback with a valid `state` counts against the login rate limit until it succeeds. Failures are counted in `ezdash_login_failures_total` (`oidc_denied`, `oidc_invalid_state`, `oidc_invalid_token`) and shown as a short error page with a link back to the dashboard. Discovery happens on the first sign-in; a failed discovery is retried after 10 seconds at the earliest.

### authentik

Create a provider of type **OAuth2/OpenID Provider** and an application for it (slug `ezdash`):

- Client type *Confidential*, redirect URI (strict, type *Authorization*) `https://dash.example.com/api/auth/oidc/callback`, and the *Authorization code* grant allowed (the UI default; a provider created through the API needs `grant_types: [authorization_code]`).
- The default `openid`, `email` and `profile` scope mappings are enough; the `profile` mapping already includes the `groups` claim. authentik ignores scopes it does not know, so the default `scopes` (with `groups`) work too.
- For `provider_logout: true`, add `https://dash.example.com/` as a redirect URI of type *Logout*; authentik's invalidation flow then ends its session and returns to the dashboard.

```yaml
auth:
  oidc:
    issuer: https://authentik.example.com/application/o/ezdash/
    client_id: <client ID from the provider>
    client_secret: ${EZDASH_SECRET_OIDC_CLIENT}
    scopes: [openid, profile, email]
    button_label: authentik
    provider_logout: true   # optional
  editors:
    groups: [ezdash-admins]
```

The provider needs a **signing key** (*Signing Key* in the UI, for example the *authentik Self-signed Certificate*). Without one authentik signs ID tokens with HS256 and the client secret, which ezDash does not accept: it checks signatures only with the public keys from the provider's JWKS.

#### Example: authentik on Kubernetes, configured as a blueprint

A complete setup with authentik at `https://sso.k8s.umka-host.de` and the dashboard at `https://dash.k8s.umka-host.de`, both behind Traefik in the same cluster. The provider and application are an authentik [blueprint](https://docs.goauthentik.io/customize/blueprints/) (mounted into the worker, so nothing is clicked together):

```yaml
# authentik blueprint, e.g. blueprints/40-ezdash.yaml
version: 1
metadata:
  name: homelab - ezdash
entries:
  # authentik's own flows and scope mappings must exist first.
  - model: authentik_blueprints.metaapplyblueprint
    attrs:
      identifiers:
        name: Default - Provider authorization flow (implicit consent)
      required: true
  - model: authentik_blueprints.metaapplyblueprint
    attrs:
      identifiers:
        name: Default - Provider invalidation flow
      required: true
  - model: authentik_blueprints.metaapplyblueprint
    attrs:
      identifiers:
        name: System - OAuth2 Provider - Scopes
      required: true

  - model: authentik_providers_oauth2.oauth2provider
    id: provider-ezdash
    identifiers:
      name: ezdash
    attrs:
      authorization_flow: !Find [authentik_flows.flow, [slug, default-provider-authorization-implicit-consent]]
      invalidation_flow: !Find [authentik_flows.flow, [slug, default-provider-invalidation-flow]]
      client_type: confidential
      client_id: ezdash
      client_secret: !Env EZDASH_OIDC_CLIENT_SECRET   # env var of the authentik worker
      grant_types: [authorization_code]
      # RS256 with a published JWKS (required by ezDash, see above)
      signing_key: !Find [authentik_crypto.certificatekeypair, [name, authentik Self-signed Certificate]]
      include_claims_in_id_token: true
      redirect_uris:
        - matching_mode: strict
          url: https://dash.k8s.umka-host.de/api/auth/oidc/callback
      property_mappings:
        - !Find [authentik_providers_oauth2.scopemapping, [managed, goauthentik.io/providers/oauth2/scope-openid]]
        - !Find [authentik_providers_oauth2.scopemapping, [managed, goauthentik.io/providers/oauth2/scope-email]]
        # the profile mapping carries the "groups" claim
        - !Find [authentik_providers_oauth2.scopemapping, [managed, goauthentik.io/providers/oauth2/scope-profile]]

  - model: authentik_core.application
    id: app-ezdash
    identifiers:
      slug: ezdash                     # part of the issuer URL
    attrs:
      name: ezDash
      provider: !KeyOf provider-ezdash
      meta_launch_url: https://dash.k8s.umka-host.de
      policy_engine_mode: any

  # Optional: only members of these groups may sign in at all
  # (without a binding every authentik user can, as a viewer).
  - model: authentik_policies.policybinding
    identifiers:
      target: !KeyOf app-ezdash
      group: !Find [authentik_core.group, [name, homelab-admins]]
    attrs:
      order: 0
```

The issuer is `https://sso.k8s.umka-host.de/application/o/ezdash/` (application slug, trailing slash). The same client secret goes to the authentik worker (`EZDASH_OIDC_CLIENT_SECRET`) and to ezDash. With the Helm chart, put it into the Secret named in `secrets.existingSecret` under the key `EZDASH_SECRET_OIDC_CLIENT`, for example with your secret operator, and configure ezDash:

```yaml
# ezdash.yaml (Helm: config.files."ezdash.yaml")
auth:
  oidc:
    issuer: https://sso.k8s.umka-host.de/application/o/ezdash/
    client_id: ezdash
    client_secret: ${EZDASH_SECRET_OIDC_CLIENT}
    scopes: [openid, profile, email]
    button_label: authentik
  editors:
    groups: [homelab-admins]
  # Keep the client IP for the login rate limit (Traefik's pod network):
  # trusted_proxies: [10.244.0.0/16]
```

- The Traefik route for `dash.k8s.umka-host.de` needs **no** forward-auth middleware: anonymous visitors get ezDash's login page with the **Sign in with authentik** button. Remove an `auth: { mode: none }` that was there before; it cannot be combined with `oidc`.
- Traefik terminates TLS and sends `X-Forwarded-Proto: https`, so the derived redirect URL is `https://dash.k8s.umka-host.de/api/auth/oidc/callback` and the cookies get `Secure`. `redirect_url` is not needed.
- ezDash reaches the issuer by its public name. If that name resolves to Traefik from inside the cluster and Traefik serves a certificate from a public CA, nothing else is needed; with a private CA, mount it and set `SSL_CERT_FILE`.
- Check the result without signing in: `curl -s https://sso.k8s.umka-host.de/application/o/ezdash/.well-known/openid-configuration` must show the issuer above, and after a sign-in `GET /api/auth/me` shows `"method": "oidc"` and `"role": "editor"` for a member of `homelab-admins`.

### Keycloak

In the realm, create a client (`ezdash`) with *Client authentication* on and *Standard flow* enabled, valid redirect URI `https://dash.example.com/api/auth/oidc/callback`, and (for `provider_logout`) valid post-logout redirect URI `https://dash.example.com/`. Groups are not in the token by default: add a **Group Membership** mapper to the client's dedicated scope with token claim name `groups`, *Full group path* off and *Add to ID token* on. Alternatively use realm roles with `groups_claim: realm_access.roles`.

```yaml
auth:
  oidc:
    issuer: https://keycloak.example.com/realms/home
    client_id: ezdash
    client_secret: ${EZDASH_SECRET_OIDC_CLIENT}
    scopes: [openid, profile, email]
    button_label: Keycloak
  editors:
    groups: [ezdash-admins]
```

### Authelia

Authelia stores only a digest of the client secret; give ezDash the plain secret as a secret reference. Authelia returns profile and group claims from the userinfo endpoint by default, which ezDash queries when the ID token lacks them.

```yaml
# Authelia configuration.yml
identity_providers:
  oidc:
    clients:
      - client_id: ezdash
        client_name: ezDash
        client_secret: '$pbkdf2-sha512$...'   # digest of the secret
        public: false
        authorization_policy: two_factor
        require_pkce: true
        pkce_challenge_method: S256
        redirect_uris:
          - https://dash.example.com/api/auth/oidc/callback
        scopes: [openid, profile, email, groups]
        response_types: [code]
        grant_types: [authorization_code]
        token_endpoint_auth_method: client_secret_basic
```

```yaml
# ezdash.yaml
auth:
  oidc:
    issuer: https://auth.example.com
    client_id: ezdash
    client_secret: ${EZDASH_SECRET_OIDC_CLIENT}
    button_label: Authelia
  editors:
    groups: [ezdash-admins]
```

### WSO2 Identity Server

Register a *Traditional Web Application* with the OpenID Connect protocol, authorized redirect URL `https://dash.example.com/api/auth/oidc/callback` and the *Code* grant. Under *User Attributes*, request the user name and the groups (or roles) so they appear in the token. The issuer is the token endpoint URL (check `/oauth2/token/.well-known/openid-configuration` on your server). In recent versions `sub` is a user ID, so take the name from the `username` claim (or `email`).

```yaml
auth:
  oidc:
    issuer: https://is.example.com/oauth2/token
    client_id: <client ID>
    client_secret: ${EZDASH_SECRET_OIDC_CLIENT}
    scopes: [openid, profile, email, groups]
    username_claim: username
    groups_claim: groups        # or roles
    button_label: WSO2
  editors:
    groups: [ezdash-admins]
```

## Reverse proxy

ezDash trusts the user and groups headers only when the TCP peer address is inside `proxy.trusted`; the same headers from anywhere else are ignored. Make sure the proxy strips them from incoming client requests, and that ezDash is not reachable directly from untrusted networks. If a header is sent several times with different values the request is treated as anonymous.

oauth2-proxy (`--set-xauthrequest`, with the auth request or upstream mode):

```yaml
auth:
  proxy:
    trusted: [10.0.0.0/8]
    user_header: X-Forwarded-User
    groups_header: X-Forwarded-Groups
  editors:
    groups: [ops]
```

Authelia sends `Remote-User` and `Remote-Groups` (comma separated), which are the defaults:

```yaml
auth:
  proxy:
    trusted: [172.18.0.0/16]
  editors:
    users: [alice]
```

authentik's proxy outpost (forward auth) sends `X-authentik-username` and `X-authentik-groups`. It separates the groups with `|`, while ezDash splits the groups header at commas, so a user in several groups would arrive with one group named `a|b`. Match editors by user name, or use [native OIDC](#authentik) instead, which reads the groups from the token:

```yaml
auth:
  proxy:
    trusted: [10.244.0.0/16]          # the Traefik pods that run the forward-auth middleware
    user_header: X-authentik-username
  editors:
    users: [alice]
```

With Traefik, list `X-authentik-username` (and the other headers) in the middleware's `authResponseHeaders`; Traefik then overwrites client-sent values with the outpost's answer.

## No authentication

Without `auth` (or with an `auth` section that sets none of `proxy`, `login` and `oidc`) everybody can view and a banner says so. **Editing is always locked then** (403 "editing requires sign-in"), because anyone who can reach the server would otherwise be able to rewrite its configuration. `mode: none` is the same behaviour with the banner switched off, for setups where an outer layer (VPN, network policy) is the access control.

## What the editor does

Editors get an edit mode in the web UI: tile forms generated from the JSON schema, drag and drop, resizing, sources, and the raw YAML of `ezdash.yaml`, `sources.yaml` and `dashboard.yaml`. These three files are the only ones the editor can read or write.

- **Validation:** a change is saved only if the whole configuration still loads. Saving is atomic.
- **Conflicts:** each file has a version; saving a file that was changed on disk or by someone else in the meantime is refused with a conflict view instead of overwriting.
- **Secrets:** secret fields accept only references (`${EZDASH_SECRET_…}` or `${file:…}`, optionally after one word such as `Bearer `), never plain text. This covers `sources.*.token`, header values whose names contain `authorization`, `token`, `key`, `secret`, `pass`, `cookie` or `auth`, the password in a source URL, template params marked `secret: true` by the template, and `auth.login.password_hash`. Errors name the field, not the value.
- **Scripts:** `script` sources run commands on the server, so the editor shows them but never creates, changes, renames or deletes them, neither in the source forms nor in the raw `sources.yaml`. Edit them by hand on the server. Tiles may reference an existing script source like any other.
- **Comments:** edits through forms keep comments and formatting of the rest of the file where possible.

## History and rollback

Every saved change first stores the previous content in `<config-dir>/.history/<file>/` (one `.yaml` per version, named by timestamp). The newest 50 per file are kept. The UI lists them, shows a diff and restores one; a restore is itself a change and goes through validation and is itself recorded. Not to be confused with the time-series [history](history.md) of polled values.

## Degraded start

If the configuration is invalid at startup, ezDash still starts (`config invalid, serving degraded` in the log), serves an empty dashboard with the error, and keeps retrying while the files change. The auth settings are then read from `ezdash.yaml` on its own (cached for 2 seconds), so sign-in keeps working as long as that file is valid. If even these settings cannot be read, nobody is signed in and anonymous access is denied. Editors can open the raw file editor from the error banner and fix the file; the dashboard recovers on save.

Once a sign-in method is configured, anonymous visitors do not see the error text, only `configuration invalid – see server log`.

## Schema in your editor

The JSON schemas of the config files are served without sign-in at `/api/schema/<name>.schema.json` (`ezdash`, `sources`, `dashboard`, `template`) and can be written to disk:

```sh
ezdash schema -out schema       # or: just schema
```

For VS Code with the YAML extension, add a modeline to the top of each file:

```yaml
# yaml-language-server: $schema=http://localhost:8080/api/schema/dashboard.schema.json
```

or point it at the generated file, e.g. `$schema=../schema/dashboard.schema.json`.
