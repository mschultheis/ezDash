# Security policy

## Supported versions

Security fixes go into the latest release. Please update to it before you
report a problem.

| Version | Supported |
| --- | --- |
| latest release | yes |
| older releases | no |

## Reporting a vulnerability

Please **do not** open a public issue.

Report it through
[GitHub private vulnerability reporting](https://github.com/mschultheis/ezDash/security/advisories/new).
Include the affected version, how to reproduce it and the impact you expect.

You get an answer within a week. Once a fix is released, the advisory is
published with credit to you, unless you prefer otherwise.

## Scope

Of special interest:

- secrets (tokens, passwords from `${EZDASH_SECRET_*}` or `${file:...}`)
  reaching the browser, logs or API responses;
- bypassing authentication, CSRF protection, editor roles or kiosk tokens;
- writing outside the config and data directories through the editor;
- server-side request forgery beyond the configured sources and checks.

Script sources run commands from the config by design. Someone who can change
the config can run code in the container; that is not a vulnerability.
