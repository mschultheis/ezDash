export type Status = 'ok' | 'warn' | 'error' | 'unknown'

export interface SeriesDef {
  label: string
  unit: string
}

export interface ValueDef {
  label: string
  unit: string
}

export interface TileDef {
  id: string
  title: string
  icon: string
  href: string
  widget: string
  w: number
  h: number
  sparkline: boolean
  /** range in seconds */
  range: number
  series: SeriesDef[]
  values: ValueDef[]
  /** phone-grid override (6 tracks); null = automatic */
  mobile: { w: number; h: number; hide: boolean } | null
  keywords: string[]
  /** the tile has an HTTP/TCP check: link tiles then show a status dot too */
  check?: boolean
  /** overrides the dashboard icon_style for this tile */
  icon_color?: 'mono' | 'brand'
  /** one-line description (discovered tiles only) */
  description?: string
  /** source object of a discovered tile, e.g. "ingress media/jellyfin" (edit-mode marker) */
  discovered?: string
  /** discovered tile whose provider has been failing for discovery.stale_after */
  stale?: boolean
}

export interface Group {
  name: string
  showTitle: boolean
  tiles: TileDef[]
}

export interface Page {
  name: string
  groups: Group[]
}

/** kiosk profile; all durations in seconds */
export interface Kiosk {
  pages: string[]
  interval: number
  pause: number
  detailTimeout: number
  /** 0 = derived from the screen height */
  rows: number
}

export interface Dashboard {
  title: string
  theme: string
  noAuth: boolean
  /** auth.mode: none – no sign-in on purpose, hide the no-auth banner */
  noAuthAcknowledged: boolean
  configError: string | null
  /** theme file problem; the built-in theme is active then */
  themeError: string | null
  pages: Page[]
  kiosks: Record<string, Kiosk>
  search: { url: string }
  /** dashboard default for named icons: monochrome (theme colour) or brand colours */
  icon_style?: 'mono' | 'brand'
}

export interface ValueState {
  label: string
  value: number | null
  unit: string
  decimals?: number
  max?: number
  status: Status
  text?: string
}

export interface CheckResult {
  up: boolean
  latencyMs: number
  detail?: string
  /** set by docker/kubernetes checks (platform health); http/tcp: up decides */
  status?: 'ok' | 'warn' | 'error' | 'unknown'
}

export interface TileState {
  id: string
  status: Status
  /** unix ms */
  updated: number
  stale: boolean
  error?: string
  /** error class id (unreachable, tls, auth, ...) of the first failing value */
  error_class?: string
  /** tile-specific hint; empty: show the translated default for error_class */
  hint?: string
  /** source note, e.g. "+3 rows hidden" */
  message?: string
  values: ValueState[]
  check?: CheckResult
}

export interface RangeResult {
  labels: string[]
  units: string[]
  /** data[0] = timestamps, data[1..] = series values (null = gap) */
  data: (number | null)[][]
}

/** Live stream connection state shown in the header. */
export type Conn = 'connecting' | 'live' | 'reconnecting'

export type Role = 'none' | 'viewer' | 'editor'

/** Response of GET /api/auth/me. */
export interface Me {
  user: string
  role: Role
  method: 'proxy' | 'login' | 'oidc' | 'kiosk' | ''
  csrf: string
  authConfigured: boolean
  loginEnabled: boolean
  /** OpenID Connect sign-in is configured (button to /api/auth/oidc/login) */
  oidcEnabled?: boolean
  /** provider name for the "Sign in with …" button */
  oidcLabel?: string
}
