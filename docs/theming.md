# Theming

ezDash renders all colours, radii and spacing from CSS variables (`--ez-*`) that the server generates from a theme file. Two themes are built in; you can add your own and fine-tune the result with a `custom.css`.

## Choosing a theme

In `ezdash.yaml`:

```yaml
theme: graphite            # one theme for everybody
```

```yaml
theme:                     # follow the operating system
  dark: graphite
  light: daylight
```

- A plain name is used regardless of the system colour scheme.
- The `{dark, light}` form applies `dark` by default and `light` inside `@media (prefers-color-scheme: light)`. Both keys are required.
- Names match `^[a-z0-9-]+$` (at most 64 characters). A name that looks like a number must be quoted in YAML, otherwise it is not a string: `theme: "1990"`.
- Without a `theme:` setting, `graphite` is used.
- `?theme=<name>` on the dashboard (or kiosk) address overrides the configured theme for that browser tab, for example `/?theme=daylight`. Only plain names are accepted. The override is not stored.

Built-in themes: `graphite` (dark, the default) and `daylight` (light).

| `graphite` | `daylight` |
| --- | --- |
| ![graphite](images/dashboard-dark.png) | ![daylight](images/dashboard-light.png) |

## Theme files

A theme is a YAML file at `<config-dir>/themes/<name>.yaml`. A file with the name of a built-in theme replaces it. If a plain theme name or `dark` cannot be loaded, the built-in `graphite` is shown instead. If `light` cannot be loaded, it is dropped: no light media block is emitted and the dark theme stays in effect. In both cases editors (everybody, if no sign-in is configured) see the load error in the dashboard. The `name:` field is informational only; the file name is the theme name. Changes to theme files and `custom.css` are picked up without a restart. `ezdash check` loads the configured themes (`theme`, `dark`, `light`) and fails on an unknown name or a broken theme file.

The file must contain `ezdash_theme: 1`. The version is checked before the rest of the file is read; unknown fields are errors.

```yaml
ezdash_theme: 1
name: graphite
scheme: dark                # dark | light, sets color-scheme (default dark)
colors:                     # all nine keys are required, #rgb or #rrggbb
  page: "#16171a"
  tile: "#202226"
  line: "#2c2f35"
  text: "#e6e6e9"
  muted: "#8a8d96"
  ok: "#5cd38e"
  warn: "#e8b45a"
  bad: "#f07a6a"
  accent: "#7aa7ff"
radius: 8                   # 0-32 px
gap: 8                      # 0-32 px
row_height: 74              # 40-200 px
padding: { x: 12, y: 10 }   # 0-32 px each (default 12 / 10)
compact: { row_height: 64, gap: 6, padding: { x: 10, y: 8 } }
density: comfortable        # comfortable | compact (default comfortable)
font: 'Inter, -apple-system, "Segoe UI", sans-serif'
chart: ["#7aa7ff", "#b48cff", "#5cd38e", "#e8b45a", "#f07a6a", "#5fc9d6"]
```

| Field | Limits |
| --- | --- |
| `ezdash_theme` | must be `1` |
| `scheme` | `dark` or `light` |
| `colors.*` | exactly `page`, `tile`, `line`, `text`, `muted`, `ok`, `warn`, `bad`, `accent`; each `#rgb` or `#rrggbb` |
| `radius`, `gap` | 0-32 (default 0 if omitted) |
| `row_height` | required, 40-200 (no default) |
| `padding.x`, `padding.y` | 0-32 |
| `compact.row_height` | 40-120 (default 64) |
| `compact.gap`, `compact.padding.x`, `compact.padding.y` | 0-32 (defaults 6, 10, 8) |
| `density` | `comfortable` or `compact`; `compact` uses the `compact` values on all screen sizes |
| `font` | required, at most 200 characters of letters, digits, space and `, ' " -` |
| `chart` | 1-12 colours, `#rgb` or `#rrggbb` |

The `compact` block holds the sizes used on narrow screens (below 700 px, see [mobile.md](mobile.md)).

## Variables

`GET /api/theme.css` serves one `:root` block with, among others: `--ez-page`, `--ez-tile`, `--ez-line`, `--ez-text`, `--ez-muted`, `--ez-ok`, `--ez-warn`, `--ez-bad`, `--ez-accent`, `--ez-radius`, `--ez-gap`, `--ez-row`, `--ez-pad-x`, `--ez-pad-y`, the compact counterparts `--ez-row-c`, `--ez-gap-c`, `--ez-pad-x-c`, `--ez-pad-y-c`, `--ez-font` and `--ez-chart-1` ... `--ez-chart-N`. `?name=<theme>` selects a theme explicitly (this is what `?theme=` uses). The fixed spacing scale `--ez-space-1` ... `--ez-space-5` (4, 8, 12, 16, 24 px) is not part of a theme but can be overridden in `custom.css`.

## custom.css

`<config-dir>/custom.css` is served as `GET /api/custom.css` and loaded after the theme. Use it for what a theme cannot express. A missing file is fine; a file larger than 256 KiB is ignored (logged once).

```css
.ez-tile-header { letter-spacing: .04em; }
.ez-stat .v     { font-weight: 600; }
```

Stable class names (they stay when the internal markup changes):

| Class | Element |
| --- | --- |
| `ez-app` | outer container of the dashboard |
| `ez-header` | top bar |
| `ez-pagebar` | page tabs |
| `ez-search` | search field |
| `ez-group` | the single container around all groups of the page |
| `ez-tile-header` | tile title row |
| `ez-tile-body` | tile content |
| `ez-stat` | stat widget content (inner `.v` is the value) |
| `ez-chart` | graph canvas |
| `ez-detail` | detail dialog |
| `ez-kiosk` | `<html>` element on kiosk pages |
| `ez-kiosk-view` | kiosk root |
| `ez-kiosk-status` | kiosk status bar |

Prefer overriding `--ez-*` variables over restyling elements. Offline, the last loaded theme and `custom.css` are served from the cache.

## Icons

A tile's `icon` is one or two characters or an emoji, or the name of an
icon (`[a-z0-9-]+`, 3 to 64 characters, for example `jellyfin`). A name is looked up in this
order:

1. `<config-dir>/icons/<name>.svg` or `.png` (your own icons win),
2. the icons bundled in ezDash (one per built-in integration),
3. the remote icon set, see below,
4. otherwise the first letter of the title is shown.

By default icons are drawn in the theme's text colour (monochrome), so they
fit every theme. Set `icon_style` in `ezdash.yaml` for the whole dashboard,
and `icon_color` on a tile to override it:

```yaml
# ezdash.yaml
icon_style: brand          # mono (default) or brand: the original colours
```

```yaml
# dashboard.yaml
- { title: Jellyfin, widget: link, href: https://jellyfin.home.example, icon: jellyfin, icon_color: mono }
```

### Remote icons

A name that is neither your own nor bundled is fetched **by the ezDash
server** from the [dashboard-icons](https://github.com/homarr-labs/dashboard-icons)
set (SVG first, then PNG; at most 512 KB, image types only) and cached in
`<config-dir>/.ezdash/icons/`. Misses are cached for 24 hours. Browsers
never contact a third party; they load icons from ezDash itself. At most
four remote fetches run at once. Homepage icon names work as they are.

```yaml
# ezdash.yaml
icons:
  remote: false            # default true; off: bundled and your own icons only
  remote_base: https://icons.home.example/dashboard-icons   # a mirror, https only
```

Switch `remote` off for air-gapped installs (tiles without a known icon show
their first letter) or point `remote_base` at a mirror with the same layout
(`<base>/svg/<name>.svg`, `<base>/png/<name>.png`).
