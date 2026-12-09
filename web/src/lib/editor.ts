// Client of the editor API (/api/editor/*, role editor) and the pure helpers
// of the edit mode (preview, drop position, resize snapping).
import { ApiError, apiSend } from './auth'
import { clean, type JSONSchema } from './schemaform'
import type { Dashboard, TileDef } from './types'

/**
 * 409 on a stale version: the file changed meanwhile. content/version are
 * the server's current file; file and baseVersion name the write that failed
 * (the version it was based on).
 */
export class ConflictError extends Error {
  constructor(
    public content: string,
    public version: string,
    public file?: EditFile,
    public baseVersion?: string,
  ) {
    super('conflict')
    this.name = 'ConflictError'
  }
}

/** 422: validation failed, unsafe edit or locked script source. */
export class ValidationError extends Error {
  constructor(message: string) {
    super(message)
    this.name = 'ValidationError'
  }
}

export interface Pos {
  page: number
  group: number
  /** -1: append */
  index: number
}

export type TileObj = Record<string, unknown>
export type EditFile = 'ezdash.yaml' | 'sources.yaml' | 'dashboard.yaml'

export interface EditorSchema {
  tile: JSONSchema
  sources: Record<string, JSONSchema>
  sourceTypes: string[]
}

export interface TileDoc {
  tile: TileObj
  pos: Pos
  version: string
}

export interface Written {
  version: string
}

export interface HistoryEntry {
  id: string
  time: string
  version: string
  size: number
}

/** The write a request is: its file and base version (for ConflictError). */
type WriteOf = [file: EditFile, baseVersion: string]

async function call<T>(method: string, url: string, body?: unknown, write?: WriteOf): Promise<T> {
  try {
    return await apiSend<T>(method, url, body)
  } catch (e) {
    if (e instanceof ApiError) {
      const b = (e.body ?? {}) as { error?: unknown; content?: unknown; version?: unknown }
      if (e.status === 409 && b.error === 'conflict')
        throw new ConflictError(String(b.content ?? ''), String(b.version ?? ''), write?.[0], write?.[1])
      if (e.status === 422) throw new ValidationError(typeof b.error === 'string' ? b.error : e.message)
    }
    throw e
  }
}

const enc = encodeURIComponent
const E = '/api/editor'
const D: EditFile = 'dashboard.yaml'
const SRC: EditFile = 'sources.yaml'
export const EDIT_FILES: EditFile[] = ['dashboard.yaml', 'sources.yaml', 'ezdash.yaml']

export const getSchema = () => call<EditorSchema>('GET', `${E}/schema`)

export const getFile = (name: EditFile) => call<{ name: string; content: string; version: string }>('GET', `${E}/files/${name}`)
export const putFile = (name: EditFile, content: string, version: string) =>
  call<Written>('PUT', `${E}/files/${name}`, { content, version }, [name, version])

export const getTile = (id: string) => call<TileDoc>('GET', `${E}/tiles/${enc(id)}`)
/** tile is the full tile object: missing keys are removed from the YAML. */
export const putTile = (id: string, tile: TileObj, version: string) => call<Written>('PUT', `${E}/tiles/${enc(id)}`, { tile, version }, [D, version])
export const createTile = (pos: Pos, tile: TileObj, version: string) => call<Written>('POST', `${E}/tiles`, { pos, tile, version }, [D, version])
/** Appends to the end of the named group, adding group and page if missing (Pin). */
export const appendTile = (at: { page: string; group: string }, tile: TileObj, version: string) =>
  call<Written>('POST', `${E}/tiles`, { at, tile, version }, [D, version])
/** pos.index is relative to the list after removing the tile. */
export const moveTile = (id: string, pos: Pos, version: string) => call<Written>('POST', `${E}/tiles/${enc(id)}/move`, { pos, version }, [D, version])
export const deleteTile = (id: string, version: string) => call<Written>('DELETE', `${E}/tiles/${enc(id)}?version=${enc(version)}`, undefined, [D, version])

/** One step of a test run (server: source.TraceStep); every string is secret-free. */
export interface TraceStep {
  kind: 'login' | 'request' | 'value'
  method?: string
  path?: string
  status?: number
  duration_ms: number
  content_type?: string
  label?: string
  result?: string
  error_class?: string
  error?: string
  body?: string
}

/**
 * Runs the queries of a tile once without saving it. A 400 (the tile does
 * not load) or 429 (rate limit, retryAfter set) rejects with an ApiError whose message is the
 * server's text.
 */
/** The integration's own hints by error class come with the steps. */
export const testTile = (tile: TileObj) => call<{ steps: TraceStep[]; hints?: Record<string, string> }>('POST', `${E}/test`, { tile })

export const listSources = () => call<{ names: string[]; version: string }>('GET', `${E}/sources`)
export const getSource = (name: string) => call<{ source: TileObj; version: string }>('GET', `${E}/sources/${enc(name)}`)
export const putSource = (name: string, source: TileObj, version: string) =>
  call<Written>('PUT', `${E}/sources/${enc(name)}`, { source, version }, [SRC, version])
export const createSource = (name: string, source: TileObj, version: string) =>
  call<Written>('POST', `${E}/sources`, { name, source, version }, [SRC, version])
export const deleteSource = (name: string, version: string) =>
  call<Written>('DELETE', `${E}/sources/${enc(name)}?version=${enc(version)}`, undefined, [SRC, version])

export const listHistory = (name: EditFile) => call<{ entries: HistoryEntry[] }>('GET', `${E}/history/${name}`)
export const getHistory = (name: EditFile, id: string) =>
  call<{ content: string; version: string }>('GET', `${E}/history/${name}/${enc(id)}`)
export const restoreHistory = (name: EditFile, id: string, version: string) =>
  call<Written>('POST', `${E}/history/${name}/${enc(id)}/restore`, { version }, [name, version])

/**
 * The content of file at version, if the history still holds it (a version
 * replaced by an editor write); null otherwise.
 */
export async function contentOfVersion(file: EditFile, version: string): Promise<string | null> {
  const { entries } = await listHistory(file)
  const e = entries.find((x) => x.version === version)
  return e ? (await getHistory(file, e.id)).content : null
}

// ---- pure helpers ----

/** Name rule of new sources (server: sourceNameRe). */
export const isSourceName = (s: string) => /^[a-z0-9][a-z0-9_-]{0,62}$/.test(s)

/** The editable file a config error message names (default dashboard.yaml). */
export function fileOfError(msg: string | null | undefined): EditFile {
  const m = /\b(ezdash|sources|dashboard)\.yaml\b/.exec(msg ?? '')
  return m ? (`${m[1]}.yaml` as EditFile) : 'dashboard.yaml'
}

const SIZES: Record<string, { w: number; h: number }> = {
  '': { w: 2, h: 2 },
  s: { w: 2, h: 1 },
  m: { w: 2, h: 2 },
  l: { w: 4, h: 2 },
  xl: { w: 8, h: 2 },
}

/** Mirrors config.ParseSize: s, m, l, xl, WxH (1–8 x 1–6) or empty (m); null when invalid. */
export function parseSize(s: unknown): { w: number; h: number } | null {
  const v = typeof s === 'string' ? s : ''
  if (v in SIZES) return SIZES[v]
  const m = /^([1-8])x([1-6])$/.exec(v)
  return m ? { w: Number(m[1]), h: Number(m[2]) } : null
}

const isTemplate = (t: TileObj) => typeof t.template === 'string' && t.template !== ''

/** The tile as it is sent: cleaned, without the fields of the other tile kind. */
export function tileForSave(t: TileObj): TileObj {
  const out = clean({ ...t })
  if (isTemplate(out)) for (const k of ['widget', 'values', 'series', 'sparkline']) delete out[k]
  else delete out.params
  return out
}

/** base with the draft t applied; keys absent from t keep the base value. */
function previewTile(base: TileDef, t: TileObj): TileDef {
  const size = (t.size === undefined ? null : parseSize(t.size)) ?? { w: base.w, h: base.h }
  const str = (k: 'title' | 'icon' | 'href') => (typeof t[k] === 'string' ? (t[k] as string) : base[k])
  return {
    ...base,
    title: str('title'),
    icon: str('icon'),
    href: str('href'),
    widget: !isTemplate(t) && typeof t.widget === 'string' && t.widget ? t.widget : base.widget,
    w: size.w,
    h: size.h,
  }
}

export const NEW_TILE_ID = '__ezdash_new__'

/**
 * Whether a tap on tile id may open the tile editor: not while an editor
 * (with a possibly dirty draft) is open, and never for the preview of an
 * unsaved new tile.
 */
export function canOpenTile(id: string, editorOpen: boolean): boolean {
  return !editorOpen && id !== NEW_TILE_ID
}

/**
 * A copy of d with the draft t applied to tile id (title, icon, link, size,
 * widget). id null: t is a new tile, inserted at pos.
 */
export function previewDashboard(d: Dashboard, id: string | null, t: TileObj, pos?: Pos): Dashboard {
  const out: Dashboard = {
    ...d,
    pages: d.pages.map((p) => ({ ...p, groups: p.groups.map((g) => ({ ...g, tiles: g.tiles.slice() })) })),
  }
  if (id === null) {
    const g = pos && out.pages[pos.page]?.groups[pos.group]
    if (!g) return out
    const base: TileDef = {
      id: NEW_TILE_ID, title: '', icon: '', href: '', widget: 'stat', w: 2, h: 2,
      sparkline: false, range: 0, series: [], values: [], mobile: null, keywords: [],
    }
    const at = pos!.index < 0 || pos!.index > g.tiles.length ? g.tiles.length : pos!.index
    g.tiles.splice(at, 0, previewTile(base, t))
    return out
  }
  for (const p of out.pages)
    for (const g of p.groups) {
      const i = g.tiles.findIndex((x) => x.id === id)
      if (i >= 0) g.tiles[i] = previewTile(g.tiles[i], t)
    }
  return out
}

/**
 * The move target for dropping the tile at from before (after = false) or
 * after tile targetIndex of group targetGroup on the same page; the index is
 * relative to the list after removal. null: the tile stays where it is.
 */
export function dropPos(from: Pos, targetGroup: number, targetIndex: number, after: boolean): Pos | null {
  let index = targetIndex + (after ? 1 : 0)
  if (targetGroup === from.group) {
    if (index === from.index || index === from.index + 1) return null
    if (from.index < index) index--
  }
  return { page: from.page, group: targetGroup, index }
}

/** Phase of a pointer gesture (drag or resize) on a tile. */
export type Phase = 'move' | 'end' | 'cancel'

export interface GridMetrics {
  colW: number
  rowH: number
  gap: number
  /** narrow layout: only the height changes */
  mobile: boolean
}

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))

/** Size after dragging the resize handle by dx/dy pixels, snapped to the grid (max 8x6). */
export function snapSize(w: number, h: number, dx: number, dy: number, m: GridMetrics): { w: number; h: number } {
  const nw = m.mobile ? w : clamp(w + Math.round(dx / (m.colW + m.gap)), 1, 8)
  const nh = clamp(h + Math.round(dy / (m.rowH + m.gap)), 1, 6)
  return { w: nw, h: nh }
}
