# Kiosk

A kiosk is a full-screen, hands-off view for wall and rack displays at `/kiosk/<profile>`. It rotates through screens of tiles, never scrolls, and jumps to a tile that turns to error.

![Kiosk rotating through screens on a 1280x400 display](images/kiosk.gif)

<img src="images/kiosk-rack10.png" alt="Kiosk on a 1280x800 display" width="640">

## Profiles

Profiles live in `dashboard.yaml` under `kiosks:`. The profile name matches `^[a-z0-9-]{1,32}$`.

```yaml
kiosks:
  rack:                    # /kiosk/rack
    pages: [Home]          # optional, default: all pages in order
    interval: 20s          # time per screen
    pause: 60s             # pause after a tap
    detail_timeout: 30s    # a detail view closes itself after this
    rows: 4                # optional, default: derived from the screen height
  rack10:
    rows: 8
```

| Field | Default | Limits |
| --- | --- | --- |
| `pages` | all pages | must name existing pages; tiles appear in this page order |
| `interval` | `20s` | 5s - 1h |
| `pause` | `60s` | 5s - 1h |
| `detail_timeout` | `30s` | 5s - 10m |
| `rows` | `0` (automatic) | 0 or 2 - 12 |

Durations are written like `20s` or `1m`. A profile is validated when the config loads; an error keeps the previous config active.

## Layout

- A screen has 8 columns. Rows are `rows`, or `round((window height - 28 px status bar) / 95)` limited to 2-12: a 1280x400 display gets 4 rows, a 1280x800 display 8.
- Tiles keep their order and go to the first free spot of the current screen. A tile that does not fit starts a new screen; earlier screens are not backfilled. Tiles wider or taller than the screen are clamped. `link` tiles are skipped (nothing to monitor).
- Pagination is automatic. With a single screen nothing rotates.
- A new `error` status jumps to the screen with that tile and restarts the interval. While paused or while a detail view is open the jump waits until it can happen.
- The status bar at the top shows, from left to right: the clock (HH:MM), the dashboard title, a connection dot, the error and warning counts (or "all ok"), "offline" and "paused" hints, a config-error marker (warning sign, with the error as tooltip) and, with more than one screen, one dot per screen with the active one highlighted.
- The mouse cursor is hidden and the context menu is disabled. The screen is kept awake with the Wake Lock API where the browser supports it (it is re-requested when the page becomes visible again).

## Tokens

A kiosk has no password. It signs in with a token. Tokens need the sign-in service; the kiosk session is always a **viewer**, whatever `auth.editors` says, so it can never edit.

1. Sign in as an editor and open the editor panel "Kiosk".
2. Pick a profile, give the token a name (1-64 characters, for example "Rack display") and create it.
3. The address is shown **once**: `https://host/kiosk/<profile>#token=ezk_...`. Copy it; it cannot be shown again.
4. Open that address on the display.

The token sits in the URL fragment (`#token=`), which the browser never sends to a server. The page posts it to `/api/kiosk/session`; the server answers with an `HttpOnly` cookie (`ezdash_kiosk`, `SameSite=Lax`, `Secure` on HTTPS) valid for 400 days, and the page removes the fragment from the address bar and the history. After that, reloading `/kiosk/<profile>` works without the fragment, and the token is never part of any later request.

The page removes the fragment at once and keeps the token only in memory. It exchanges the token on its own in a browser that is not signed in, and in a browser that is already a kiosk (for example a display that restarts with its token address while its old kiosk cookie is still valid). A browser with a password or proxy sign-in asks "Dieses Gerät als Kiosk anmelden?" first; the token is used only after a click on the button. This stops a crafted link from silently switching a signed-in browser to a kiosk session. Until the server has answered who is signed in, the page shows "Verbinde…" and asks again after 1, 2, 4 and 8 seconds, then every 15 seconds. Pasting a new token address into an open kiosk follows the same rule, without a reload. Signing out removes the kiosk cookie as well.

To revoke a token, open the "Kiosk" panel and revoke it. The display is signed out at once and shows "Kiosk-Token fehlt oder wurde widerrufen." Replacing the session key (`<config-dir>/.ezdash/session.key`) also ends all kiosk sessions.

Storage and limits:

- Tokens are kept in `<config>/.ezdash/kiosk-tokens.json` (directory mode 0700, file mode 0600). Only the SHA-256 of each token is stored, never the token itself.
- A malformed `kiosk-tokens.json` is moved aside to `kiosk-tokens.json.bad-<unix time>` (mode 0600; the path is logged at ERROR) and ezDash starts without kiosk tokens. Inspect or delete the moved file; it is never overwritten.
- A token is `ezk_` plus 43 characters (32 random bytes, base64url). At most 50 tokens exist; revoke old ones to create more.
- Token and hash never appear in logs, error messages or API answers; the token is returned once, in the answer to its creation.
- Token logins share the rate limit of password logins. Failed token logins are counted in `ezdash_login_failures_total` with reason `kiosk_invalid` (refused by the limiter: `rate_limited`).
- A token carries the profile name it was created for in the generated address; the cookie itself grants viewer access to the dashboard, it is not restricted to that profile.

## Browser setup

Use a kiosk-capable browser in full-screen mode. Chromium example:

```sh
chromium --kiosk --noerrdialogs --disable-infobars \
  'https://dash.example.com/kiosk/rack#token=ezk_...'
```

After the first start the cookie is stored in the browser profile; later starts can use the plain `https://dash.example.com/kiosk/rack`. Add `?theme=<name>` to pick a theme for that display; the query is kept when the fragment is removed.

## Touch operation

- Tap anywhere: next screen, and rotation pauses for `pause`.
- Long press (600 ms or more) on a tile: opens its detail view, which closes itself after `detail_timeout`. The rotation does not advance while it is open.
- A press that moves 10 px or more is neither.

## Target sizes

The layout is designed for 1280x400 (4 rows) and 1280x800 (8 rows) displays. For other sizes set `rows` explicitly.
