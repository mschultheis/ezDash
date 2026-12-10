# OAuth2 and workload identity

The [`oauth2` block](http.md#oauth2-workload-identity) of an `http` or `influxdb` source gets an access token from your identity provider (IdP) and sends it as `Authorization: Bearer <token>`. This page shows complete setups. The field reference and the exact token handling (renewal, 401 retry, backoff, redaction) are in the [`http` source](http.md#oauth2-workload-identity).

Three ways to authenticate ezDash at the IdP:

| | ezDash holds | Grant |
| --- | --- | --- |
| Client secret | a client secret (or an app password) | `client_credentials` |
| Keyless, client assertion | nothing: a Kubernetes service account token proves who it is | `client_credentials` with `client_assertion` |
| Keyless, token exchange | a client secret plus the service account token | `token_exchange` |

"Keyless" (workload identity federation) means no long-lived secret for ezDash: the kubelet issues a short-lived service account token for the IdP's audience, rotates it, and ezDash reads the file again for every token request.

!!! info "What was tested live"
    Verified against **WSO2 Identity Server 7.3.0** (Docker image `wso2/wso2is:7.3.0`): `client_credentials` with the secret as HTTP Basic and in the form body, `token_exchange` with a trusted token issuer (a self-made issuer with a PEM certificate, and a real projected service account token from a Kubernetes v1.37 kind cluster with the issuer's JWKS URL), and `jwt_bearer`. Also verified: renewal before expiry with 120-second tokens, a rotated subject token file being picked up, and `SSL_CERT_FILE` for WSO2's self-signed certificate. The authentik, Keycloak and oauth2-proxy setups below follow their documentation and were **not** tested live.

## Plain client credentials

Any OAuth2 server with the client credentials grant:

```yaml
sources:
  argocd:
    type: http
    url: https://argocd.example.com/api/v1
    oauth2:
      token_url: https://idp.example.com/oauth2/token
      client_id: ezdash
      client_secret: ${EZDASH_SECRET_IDP_CLIENT}
      scope: "openid groups"         # what the API needs; optional
      # audience: https://argocd.example.com   # some IdPs (Auth0) need this
```

The secret is sent as HTTP Basic by default; set `client_auth: post` for IdPs that want `client_id` and `client_secret` in the form body.

## WSO2 Identity Server 7

### Client credentials

1. In the Console, **Applications → New Application → M2M Application**, name it `ezdash`. Or with the Application Management API (as `admin`):

    ```sh
    curl -u "admin:$WSO2_ADMIN_PASSWORD" -H 'Content-Type: application/json' \
      https://localhost:9443/api/server/v1/applications -d '{
        "name": "ezdash",
        "templateId": "m2m-application",
        "inboundProtocolConfiguration": {"oidc": {
          "grantTypes": ["client_credentials", "urn:ietf:params:oauth:grant-type:token-exchange"],
          "accessToken": {"type": "JWT"}
        }}}'
    ```

    The client id and secret are on the app's **Protocol** tab (API: `GET /api/server/v1/applications/<id>/inbound-protocols/oidc`). Choose **JWT** as access token type so the target app can validate tokens itself.

2. Authorize the API resources and scopes the target needs (**API Authorization** tab) if it checks scopes.

3. The source:

    ```yaml
    oauth2:
      token_url: https://is.example.com/oauth2/token
      client_id: <client id>
      client_secret: ${EZDASH_SECRET_WSO2}
    ```

WSO2 issues tokens with `iss` = `https://<host>/oauth2/token`; its JWKS is at `/oauth2/jwks` and the discovery document at `/oauth2/token/.well-known/openid-configuration`. A wrong secret shows up as `oauth2 token request failed: HTTP 401 (invalid_client: Client credentials are invalid.)`.

### Token exchange with a trusted token issuer (keyless on Kubernetes)

WSO2 does not accept a Kubernetes service account token as a client assertion (its `private_key_jwt` needs `iss` = `sub` = the client id). Use token exchange instead: ezDash authenticates as the app and exchanges the service account token for a WSO2 access token whose `sub` is `system:serviceaccount:<namespace>:<name>`.

1. On the app, enable the **Token Exchange** grant (Protocol tab), as in the API call above.
2. **Connections → New Connection → Trusted Token Issuer**:
    - **Trusted token issuer** (`iss`): the cluster's issuer, `kubectl get --raw /.well-known/openid-configuration` shows it (kubeadm and kind default: `https://kubernetes.default.svc.cluster.local`).
    - **Alias**: the value your tokens carry in `aud`. WSO2 accepts a subject token whose `aud` contains its own token endpoint URL or this alias; the examples use the token endpoint for both.
    - **JWKS endpoint**: the cluster's JWKS URL, reachable from WSO2 with a certificate WSO2 trusts (see [Kubernetes](#kubernetes-keyless-setup)). Kubernetes signing keys have no certificate, so the certificate upload option does not apply.

    API equivalent:

    ```sh
    curl -u "admin:$WSO2_ADMIN_PASSWORD" -H 'Content-Type: application/json' \
      https://localhost:9443/api/server/v1/identity-providers -d '{
        "name": "k8s-cluster",
        "templateId": "trusted-token-issuer",
        "idpIssuerName": "https://kubernetes.default.svc.cluster.local",
        "alias": "https://is.example.com/oauth2/token",
        "certificate": {"jwksUri": "https://k8s-oidc.example.com/openid/v1/jwks"}
      }'
    ```

3. The source; the projected token's audience is the WSO2 token endpoint:

    ```yaml
    oauth2:
      token_url: https://is.example.com/oauth2/token
      grant: token_exchange
      client_id: <client id>
      client_secret: ${EZDASH_SECRET_WSO2}
      subject_token: ${file:/secrets/tokens/idp}
      requested_token_type: urn:ietf:params:oauth:token-type:access_token
    ```

In the live test the subject did not need a local WSO2 user ("Require linked local account" off, the default). The exchanged token carried `sub` = the service account and `aud` = the client id. An unknown issuer is reported as `HTTP 400 (invalid_request: No Registered IDP found for the JWT with issuer name : ...)`.

`grant: jwt_bearer` with `assertion: ${file:...}` works with the same trusted token issuer (RFC 7523 authorization grant; tested live). Token exchange is the documented WSO2 flow for this, so prefer it.

## authentik

Token endpoint: `https://authentik.example.com/application/o/token/`. Create an **OAuth2/OpenID provider** (confidential) with an application.

**App password** (a service account user with an app password token):

```yaml
oauth2:
  token_url: https://authentik.example.com/application/o/token/
  client_id: <provider client id>
  client_auth: none            # the app password authenticates, not a client secret
  params:
    username: svc-ezdash
    password: ${EZDASH_SECRET_AUTHENTIK_APP_PASSWORD}
```

The token in `password` must be an **app password** (token intent "App password") of an active user, not an API token.

**Keyless with a Kubernetes service account token** (federated source):

1. Create an **OAuth Source** (OpenID Connect) for the cluster with its OIDC well-known URL or JWKS URL, or paste the JWKS.
2. In the provider, select it under **Federated OIDC Sources**.
3. The source:

    ```yaml
    oauth2:
      token_url: https://authentik.example.com/application/o/token/
      client_id: <provider client id>
      client_assertion: ${file:/secrets/tokens/idp}
    ```

authentik creates a service account `<provider name>-<sub>` for the token. According to its source code it checks the signature (`kid` must be in the stored JWKS) and `exp`, but **not** `aud` or `iss`: bind an expression policy to the application that checks `request.context["oauth_jwt"]["iss"]` (and `sub`), or any workload that can get a token signed by the cluster gets in. Not tested live.

## Keycloak

Token endpoint: `https://keycloak.example.com/realms/<realm>/protocol/openid-connect/token`.

- **Client credentials:** a client with **Client authentication** on and **Service account roles** enabled; use the plain client credentials example above.
- **Keyless with a Kubernetes service account token** (federated client authentication, preview in Keycloak 26.4/26.5, supported from 26.6): add an identity provider of type **Kubernetes** (issuer defaults to `https://kubernetes.default.svc.cluster.local`), and on the client's **Credentials** tab set **Client Authenticator** to **Signed JWT - Federated** with that provider and the federated subject `system:serviceaccount:<namespace>:<name>`. The projected token's `audience` must be the realm issuer URL (`https://keycloak.example.com/realms/<realm>`), with at most 3600 seconds lifetime.

    ```yaml
    oauth2:
      token_url: https://keycloak.example.com/realms/home/protocol/openid-connect/token
      client_id: ezdash
      client_assertion: ${file:/secrets/tokens/idp}
    ```

- Keycloak's standard token exchange only exchanges tokens Keycloak issued itself, so it is not a keyless option for Kubernetes tokens.

Not tested live.

## Kubernetes keyless setup

Three pieces: a token for ezDash, an IdP that trusts the cluster's signing keys, and the `oauth2` block.

**1. The projected service account token.** With the Helm chart:

```yaml
secretFiles:
  # existingSecret: ezdash-secret-files   # optional, mounted next to the tokens
  serviceAccountTokens:
    - name: idp                                    # /secrets/tokens/idp
      audience: https://is.example.com/oauth2/token
      expirationSeconds: 3600                      # optional, at least 600
```

Without the chart, a projected volume below the secrets directory:

```yaml
spec:
  serviceAccountName: ezdash
  automountServiceAccountToken: false   # the projected token does not need it
  containers:
    - name: ezdash
      volumeMounts:
        - name: secret-files
          mountPath: /secrets
          readOnly: true
  volumes:
    - name: secret-files
      projected:
        sources:
          - serviceAccountToken:
              path: tokens/idp
              audience: https://is.example.com/oauth2/token
              expirationSeconds: 3600
```

The `audience` is what the IdP expects in `aud` (WSO2: its token endpoint or the trusted token issuer's alias; Keycloak: the realm URL). The kubelet renews the token when it is older than 80 % of its lifetime and ezDash reads the file again for every token request.

**2. The cluster's issuer and keys.** The IdP must verify the token's signature with the cluster's public keys:

- Issuer and keys: `kubectl get --raw /.well-known/openid-configuration` and `kubectl get --raw /openid/v1/jwks`.
- By default these endpoints need authentication. To let an IdP outside the cluster fetch them, allow anonymous access to the discovery endpoints only:

    ```sh
    kubectl create clusterrolebinding service-account-issuer-discovery-unauthenticated \
      --clusterrole=system:service-account-issuer-discovery --group=system:unauthenticated
    ```

    and make the API server reachable from the IdP with a certificate the IdP trusts (or publish the discovery document and JWKS on a web server, as managed clusters do with a public issuer URL).
- A copied JWKS (pasted into the IdP, or served from a file) works too but has to be updated when the cluster's signing key changes.

In the live test WSO2 fetched the kind cluster's JWKS from a plain local web server serving `kubectl get --raw /openid/v1/jwks`; the API-server route with anonymous discovery access was not tested.

**3. The source**, e.g. for WSO2 the token exchange example above, or for authentik and Keycloak the `client_assertion` examples.

## oauth2-proxy in front of an app

oauth2-proxy can accept IdP-issued JWTs instead of a browser login:

```sh
oauth2-proxy ... \
  --skip-jwt-bearer-tokens=true \
  --extra-jwt-issuers=https://is.example.com/oauth2/token=<audience>
```

Config file: `skip_jwt_bearer_tokens = true`, `extra_jwt_issuers = ["https://is.example.com/oauth2/token=<audience>"]`.

- The token's signature and issuer are checked with the issuer's discovery document (or `<issuer>/.well-known/jwks.json`), and its `aud` must contain `<audience>` (for the proxy's own provider: `--client-id` or an `--oidc-extra-audience`). For WSO2 client credentials tokens, `aud` is ezDash's client id.
- The bearer token becomes the session; the email falls back to `sub`, so `email_domains` must allow it (`*` for machine identities) and any `--allowed-group` checks must match the token's claims.
- The `Authorization` header is passed on to the app.

Not tested live.

!!! warning "The proxy is not the app"
    oauth2-proxy lets ezDash's request through; the app behind it still decides what the request may do. Most homelab apps (Sonarr, Radarr, Pi-hole, ...) ignore the proxy's identity and still want their own API key, so set it too (for example `headers: { X-Api-Key: ${EZDASH_SECRET_SONARR} }` next to `oauth2`). The IdP token replaces an app's own credentials only if the app validates the JWT itself (Grafana `[auth.jwt]`, Argo CD with an external OIDC provider, the Kubernetes API with JWT authentication) or trusts the proxy's identity headers.
