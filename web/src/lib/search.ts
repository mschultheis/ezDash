import type { Dashboard, Group, Page, TileDef } from './types'

export interface Hit {
  tile: TileDef
  page: string
  group: string
}

export const DEFAULT_SEARCH_URL = 'https://duckduckgo.com/?q={q}'

/** Lower-case, accent-free form used for matching. */
export function norm(s: string): string {
  return s.normalize('NFKD').replace(/\p{M}/gu, '').toLowerCase()
}

/**
 * Tiles of all pages matching every word of q in title, group, page or keywords.
 * Title-prefix hits come first, then config order. Phone-hidden tiles count too.
 */
export function searchTiles(d: Dashboard, q: string): Hit[] {
  const words = norm(q).split(/\s+/).filter(Boolean)
  if (words.length === 0) return []
  const prefix: Hit[] = []
  const rest: Hit[] = []
  for (const p of d.pages)
    for (const g of p.groups)
      for (const t of g.tiles) {
        const title = norm(t.title)
        const hay = [title, norm(g.name), norm(p.name), ...t.keywords.map(norm)]
        if (!words.every((w) => hay.some((h) => h.includes(w)))) continue
        const hit = { tile: t, page: p.name, group: g.name }
        ;(title.startsWith(words[0]) ? prefix : rest).push(hit)
      }
  return [...prefix, ...rest]
}

/** Synthetic page for the grid: one titled group per source page, in hit order. */
export function resultPage(hits: Hit[]): Page {
  const groups: Group[] = []
  for (const h of hits) {
    let g = groups.find((x) => x.name === h.page)
    if (!g) groups.push((g = { name: h.page, showTitle: true, tiles: [] }))
    g.tiles.push(h.tile)
  }
  return { name: '', groups }
}

export function webSearchURL(tpl: string, q: string): string {
  return (tpl || DEFAULT_SEARCH_URL).replace('{q}', () => encodeURIComponent(q))
}

/** Web query of q: the text after a leading "?", else q itself, trimmed. */
export function webQuery(q: string): string {
  const t = q.trim()
  return (t.startsWith('?') ? t.slice(1) : t).trim()
}

/** What Enter does: "?" prefix = web search, no hits = web search, else first hit. */
export function searchAction(q: string, hits: number): 'web' | 'none' | 'first' {
  if (webQuery(q) === '') return 'none'
  if (q.trim().startsWith('?') || hits === 0) return 'web'
  return 'first'
}

export function isSlashShortcut(e: KeyboardEvent): boolean {
  if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey) return false
  // Shift stays allowed: "/" is Shift+7 on German keyboards.
  const t = e.target as Element | null
  return !t?.closest?.('input, textarea, select, [contenteditable]:not([contenteditable="false"])')
}
