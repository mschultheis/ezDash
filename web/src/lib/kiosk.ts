// Kiosk view: screen layout (rows, pagination), error jumps and gesture rules.
import type { Dashboard, Kiosk, Status, TileDef, TileState } from './types'

/** Columns of a kiosk screen. */
export const KIOSK_COLS = 8
/** Height of the status bar in px. */
export const STATUS_BAR = 28
/** Target row height used to derive the row count from the screen height. */
const ROW_TARGET = 95
/** A press of at least this many ms is a long press. */
export const LONG_PRESS_MS = 600
/** Pointer movement from this many px on is no tap or long press. */
export const MOVE_TOLERANCE = 10

/** A tile with its explicit grid position on a screen (1-based). */
export interface Placed {
  tile: TileDef
  col: number
  row: number
  w: number
  h: number
}

/** Rows of a screen: the profile's rows, else derived from the height (2–12). */
export function kioskRows(height: number, statusBar: number, rows: number): number {
  if (rows > 0) return rows
  return Math.min(12, Math.max(2, Math.round((height - statusBar) / ROW_TARGET)))
}

/**
 * Splits tiles into screens of cols×rows. Tiles keep their order; each goes to the
 * first free spot of the current screen (row by row, column by column). A tile that
 * does not fit starts a new screen; earlier screens are never backfilled. Link tiles
 * are left out (nothing to monitor); no empty screens.
 */
export function paginate(tiles: TileDef[], cols: number, rows: number): Placed[][] {
  const screens: Placed[][] = []
  let cur: Placed[] = []
  let used: boolean[][] = []
  const fresh = () => Array.from({ length: rows }, () => new Array<boolean>(cols).fill(false))
  const fits = (r: number, c: number, w: number, h: number) => {
    if (r + h > rows || c + w > cols) return false
    for (let y = r; y < r + h; y++) for (let x = c; x < c + w; x++) if (used[y][x]) return false
    return true
  }
  const spot = (w: number, h: number): [number, number] | null => {
    for (let r = 0; r < rows; r++) for (let c = 0; c < cols; c++) if (fits(r, c, w, h)) return [r, c]
    return null
  }
  used = fresh()
  for (const t of tiles) {
    if (t.widget === 'link' && !t.check) continue // a plain shortcut has nothing to watch
    const w = Math.max(1, Math.min(t.w, cols))
    const h = Math.max(1, Math.min(t.h, rows))
    let at = spot(w, h)
    if (!at) {
      screens.push(cur)
      cur = []
      used = fresh()
      at = [0, 0] // fits an empty screen after clamping
    }
    const [r, c] = at
    for (let y = r; y < r + h; y++) for (let x = c; x < c + w; x++) used[y][x] = true
    cur.push({ tile: t, col: c + 1, row: r + 1, w, h })
  }
  if (cur.length) screens.push(cur)
  return screens
}

/** Tiles of the profile's pages, in profile page order; unknown pages are skipped. */
export function kioskTiles(d: Dashboard, k: Kiosk): TileDef[] {
  const out: TileDef[] = []
  for (const name of k.pages) {
    const p = d.pages.find((x) => x.name === name)
    if (!p) continue
    for (const g of p.groups) out.push(...g.tiles)
  }
  return out
}

/** Ids whose status is now `error` and was not before. */
export function newErrors(prev: Record<string, Status>, next: TileState[]): string[] {
  return next.filter((s) => s.status === 'error' && prev[s.id] !== 'error').map((s) => s.id)
}

/** Index of the screen showing tile id, −1 if none. */
export function screenOf(screens: Placed[][], id: string): number {
  return screens.findIndex((s) => s.some((p) => p.tile.id === id))
}

/** Kiosk token from a location hash `#token=ezk_…`, else null. */
export function tokenFromHash(hash: string): string | null {
  const v = new URLSearchParams(hash.replace(/^#/, '')).get('token')
  return v && v.startsWith('ezk_') ? v : null
}

/** Profile name of a `/kiosk/<profile>` path, null if the path is no valid kiosk path. */
export function profileFromPath(path: string): string | null {
  const m = /^\/kiosk\/([a-z0-9-]{1,32})\/?$/.exec(path)
  return m ? m[1] : null
}

/** Classifies a finished press by its duration (ms) and pointer movement (px). */
export function pressKind(ms: number, moved: number): 'tap' | 'long' | null {
  if (moved >= MOVE_TOLERANCE) return null
  return ms < LONG_PRESS_MS ? 'tap' : 'long'
}

/**
 * Whether the long-press timer may open the detail view. The timer itself
 * guarantees the elapsed time (re-checking it against a coarse clock could
 * swallow the press), so only the movement counts.
 */
export function longPressReady(moved: number): boolean {
  return moved < MOVE_TOLERANCE
}

/**
 * What to do with a `#token=` in the address, given the current identity
 * from /api/auth/me. A browser without identity, or one that is already a
 * kiosk (a display restarted with its token address), exchanges it on its
 * own. A real password or proxy sign-in must confirm first, so a crafted
 * link cannot silently switch it to a kiosk session (login CSRF). Unknown
 * (me not loaded yet): wait and ask again.
 */
export function tokenAction(role: string | null | undefined, method: string | null | undefined): 'exchange' | 'confirm' | 'wait' {
  if (!role) return 'wait'
  if (role === 'none' || method === 'kiosk') return 'exchange'
  return 'confirm'
}

/** Delay before the n-th (0-based) retry of /api/auth/me while a token waits. */
export function meRetryDelay(n: number): number {
  return n < 4 ? 1000 * 2 ** n : 15000
}

/** Wraps fn so overlapping calls share the pending run instead of starting another. */
export function singleFlight(fn: () => Promise<void>): () => Promise<void> {
  let pending: Promise<void> | null = null
  return () => {
    pending ??= fn().finally(() => {
      pending = null
    })
    return pending
  }
}

/** Result of exchanging a kiosk token for the kiosk session cookie. */
export type SessionResult = 'ok' | 'invalid' | 'rate' | 'other'

/**
 * POST /api/kiosk/session with the token (JSON body, same-origin; the server's
 * Guard needs Content-Type application/json). 401 = invalid or revoked token,
 * 429 = rate limited.
 */
export async function kioskSession(token: string, f: typeof fetch = fetch): Promise<SessionResult> {
  let res: Response
  try {
    res = await f('/api/kiosk/session', {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ token }),
      credentials: 'same-origin',
      cache: 'no-store',
    })
  } catch {
    return 'other'
  }
  if (res.ok) return 'ok'
  return res.status === 401 ? 'invalid' : res.status === 429 ? 'rate' : 'other'
}

/** The address without its hash (token): path and query (`?theme=`) stay. */
export function addressWithoutHash(loc: { pathname: string; search: string }): string {
  return loc.pathname + loc.search
}

/**
 * Tracks tile statuses for the jump to new errors. Nothing counts before the
 * seed (the first full state, once the dashboard is loaded); errors present at
 * that point are known. New errors queue as pending until take() runs (the kiosk
 * defers it while paused or while the detail view is open); a pending tile that
 * recovers in the meantime is dropped.
 */
export class ErrorWatch {
  private known: Record<string, Status> = {}
  private seeded = false
  pending: string[] = []

  /** Full state: the first call seeds, later calls (reloads) update. */
  seed(all: TileState[]): void {
    if (this.seeded) return this.update(all)
    for (const s of all) this.known[s.id] = s.status
    this.seeded = true
  }

  update(next: TileState[]): void {
    if (!this.seeded) return
    const fresh = newErrors(this.known, next)
    for (const s of next) this.known[s.id] = s.status
    this.pending = this.pending.filter((id) => this.known[id] === 'error')
    for (const id of fresh) if (!this.pending.includes(id)) this.pending.push(id)
  }

  /** Screen of the first pending error shown on a screen (−1 if none); clears the queue. */
  take(screens: Placed[][]): number {
    const ids = this.pending
    this.pending = []
    for (const id of ids) {
      const i = screenOf(screens, id)
      if (i >= 0) return i
    }
    return -1
  }
}
