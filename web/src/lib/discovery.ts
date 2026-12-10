// Discovery panel and Pin (edit mode): the state served by
// GET /api/editor/discovery and the dashboard.yaml copy of a discovered tile.
import { apiSend } from './auth'
import type { TileObj } from './editor'
import { m } from './i18n'
import type { Page } from './types'

/** UI text of the Discovery panel and the discovered marker (web/messages/<locale>.json). */
export const SD = {
  get button() { return m.discovery_button() },
  get title() { return m.discovery_title() },
  get loading() { return m.discovery_loading() },
  get loadFailed() { return m.discovery_load_failed() },
  get none() { return m.discovery_none() },
  get waiting() { return m.discovery_waiting() },
  get issues() { return m.discovery_issues() },
  get objects() { return m.discovery_objects() },
  get noObjects() { return m.discovery_no_objects() },
  get stale() { return m.discovery_stale() },
  get pin() { return m.discovery_pin() },
  get pinning() { return m.discovery_pinning() },
  get pinFailed() { return m.discovery_pin_failed() },
  get pinGone() { return m.discovery_pin_gone() },
  counts: (p: { objects: number; tiles: number; skipped: number }) =>
    m.discovery_counts({ objects: String(p.objects), tiles: String(p.tiles), skipped: String(p.skipped) }),
  lastOK: (time: string) => m.discovery_last_ok({ time }),
  hint: (hint: string) => m.discovery_hint({ hint }),
  pinTitle: (title: string) => m.discovery_pin_title({ title }),
  marker: (object: string) => m.discovery_marker({ object }),
  state: (s: DiscoveredObject['state']) =>
    s === 'tile' ? m.discovery_state_tile() : s === 'skipped' ? m.discovery_state_skipped() : m.discovery_state_overridden(),
}

export interface ObjectRef {
  provider: string
  kind: string
  namespace: string
  /** empty for kind-level issues (403, missing CRD) */
  name: string
}

export interface DiscoveryIssue {
  ref: ObjectRef
  /** "ingress media/jellyfin" */
  object: string
  /** offending label or annotation key */
  key?: string
  error: string
}

export interface ProviderInfo {
  name: string
  /** RFC 3339; missing until the first successful poll */
  lastOK?: string
  error?: string
  hint?: string
  objects: number
  tiles: number
  skipped: number
  issues: DiscoveryIssue[]
}

/** A placed discovered tile as dashboard.yaml would hold it (params: secret references only). */
export interface DiscoveredTileDef {
  id: string
  title?: string
  icon?: string
  href?: string
  widget?: string
  size?: string
  template?: string
  params?: Record<string, string>
  check?: Record<string, string>
  /** source object, e.g. "ingress media/jellyfin" */
  discovered?: string
}

export interface DiscoveredObject {
  ref: ObjectRef
  object: string
  id: string
  /** tile: placed; skipped: invalid (see error); overridden: dashboard.yaml has the id */
  state: 'tile' | 'skipped' | 'overridden'
  error?: string
  stale?: boolean
  /** placed tiles only: what Pin writes */
  tile?: DiscoveredTileDef
}

export interface DiscoveryInfo {
  providers: ProviderInfo[]
  objects: DiscoveredObject[]
}

export const getDiscovery = () => apiSend<DiscoveryInfo>('GET', '/api/editor/discovery')

const PIN_KEYS = ['id', 'title', 'icon', 'href', 'widget', 'size', 'template', 'params', 'check'] as const

/**
 * The tile Pin writes to dashboard.yaml: the discovered tile without its
 * `discovered` marker and without empty fields. Params are copied as they
 * are, so secret params stay references (`${EZDASH_SECRET_X}`); the check
 * keeps a platform check, so the pinned tile keeps its Docker/Kubernetes
 * health.
 */
export function pinPayload(t: DiscoveredTileDef): TileObj {
  const out: TileObj = {}
  for (const k of PIN_KEYS) {
    const v = t[k]
    if (v === undefined || v === '') continue
    if (typeof v === 'object') {
      if (Object.keys(v).length) out[k] = { ...v }
    } else out[k] = v
  }
  return out
}

/** Page and group (by name) that hold tile id: where Pin appends it in dashboard.yaml. */
export function pinTarget(pages: Page[], id: string): { page: string; group: string } | null {
  for (const p of pages) {
    for (const g of p.groups) {
      if (g.tiles.some((t) => t.id === id)) return { page: p.name, group: g.name }
    }
  }
  return null
}

/** One line per provider issue; kind-level issues have no object name. */
export function issueText(provider: string, is: DiscoveryIssue): string {
  const where = is.ref.name ? is.object : `${provider} ${is.ref.kind}`
  return is.key ? `${where}: ${is.key}: ${is.error}` : `${where}: ${is.error}`
}
