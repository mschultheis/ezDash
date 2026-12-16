# Mobile, search and offline use

<img src="images/mobile.png" alt="Compact view on an iPhone" width="330">

## Compact view

Below 700 px viewport width (`COMPACT_MAX`, in CSS: `max-width: 699.98px`) ezDash switches to a compact phone layout:

- a 6-track grid, row height and gaps from the theme's `compact` block (default 64 px row, 6 px gap, 10x8 px padding), reference width 440 px (also checked at 390 px)
- automatic width: tiles with width 3 or more span all 6 tracks; small single-value stats (width 1, one value, no sparkline) span 2 tracks (three per row) from 360 px viewport width; all other tiles span 3 tracks
- height is capped: stat, status and link tiles one row, graphs at most two rows, lists at most three rows
- the header shrinks while scrolling; heights use `dvh`; safe areas of notched phones are respected; input fields use 16 px text so iOS does not zoom
- hover effects apply only where hover exists; touch targets are at least 44x44 px on coarse pointers

## `mobile:` per tile

A tile can override its phone placement in `dashboard.yaml`:

```yaml
- id: wan
  title: WAN
  widget: timeseries
  size: 4x2
  mobile: { size: l }      # s = 2x1, m = 3x1, l = 6x2, or WxH (W 1-6, H 1-4)
- id: docs
  title: Docs
  widget: link
  mobile: { hide: true }   # not shown in the compact layout
```

`size` is on the 6-track phone grid (width in tracks x height in rows). Without `mobile:` the automatic placement above applies. Unknown fields under `mobile:` are errors. `hide` only affects the compact layout; search still finds hidden tiles.

## Search

- Press `/` (outside an input) or use the search button in the header to open the search; `Esc` closes it.
- It matches every word you type, ignoring case and accents, against the tile title, group name, page name and the tile's `keywords`. Hits are shown across all pages, title-prefix matches first.
- `Enter` opens the first hit's detail view. With no hit, or when the text starts with `?`, it opens a web search instead.

```yaml
- id: nas
  title: Synology
  keywords: [storage, backup, dsm]   # up to 10 entries, 1-40 characters each
```

The web search URL is set in `ezdash.yaml`; it must be an absolute http(s) URL containing `{q}` exactly once. The default is DuckDuckGo:

```yaml
search:
  url: https://duckduckgo.com/?q={q}
```

## Errors and warnings

When tiles report an error or a warning, the summary in the header (for example "2 failures · 1 warning") is a button. It opens a list of exactly those tiles from all pages, errors first, grouped by page. The list updates live: a tile that recovers leaves it.

- The tile title opens the tile's `href`, so you land in the system that has the problem.
- A click on the tile body opens its detail view with the error text.
- `Esc`, the close button, a page tab or the search closes the list.

## Installing and offline use

ezDash is a progressive web app: use "Add to Home Screen" / "Install" in the browser. A service worker (registered in the production build, needs HTTPS or localhost) provides:

- **App shell**: the page and its assets are cached after the first visit, so the app starts without the server.
- **Last view**: `/api/dashboard`, `/api/state`, theme, `custom.css` and graph ranges are fetched network-first; when the network fails, the last cached answer is shown and the header shows "offline". Values are stale until the connection returns.
- **Never cached**: `/api/auth/*`, `/api/editor/*`, `/api/stream`, `/api/kiosk/*`, any non-GET request and any response other than 200.
- **Privacy**: the cache is cleared on sign-out, when a request answers 401, and when the signed-in identity changes, so an offline start never shows another account's data.
