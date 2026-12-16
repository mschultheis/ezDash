import type { Dashboard, Group, Page, TileState } from './types'

/**
 * Synthetic page of every tile with status error or warn, across all pages:
 * one titled group per source page, errors before warnings, config order inside.
 * The same tile counts once even if it sits on several pages.
 */
export function problemPage(d: Dashboard, states: Record<string, TileState>): Page {
  const seen = new Set<string>()
  const groups: Group[] = []
  for (const rank of ['error', 'warn'] as const)
    for (const p of d.pages)
      for (const g of p.groups)
        for (const t of g.tiles) {
          if (seen.has(t.id) || states[t.id]?.status !== rank) continue
          seen.add(t.id)
          let grp = groups.find((x) => x.name === p.name)
          if (!grp) groups.push((grp = { name: p.name, showTitle: true, tiles: [] }))
          grp.tiles.push(t)
        }
  return { name: '', groups }
}

/** Number of tiles in a page. */
export function tileCount(p: Page): number {
  return p.groups.reduce((n, g) => n + g.tiles.length, 0)
}
