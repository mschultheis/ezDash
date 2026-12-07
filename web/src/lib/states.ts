import type { TileState } from './types'

/**
 * Merges a fetched state snapshot into the current states. A fetched entry only
 * replaces the current one if it is at least as new (`updated`), so a slow
 * /api/state response cannot roll back newer values from the live stream.
 */
export function mergeStates(
  current: Record<string, TileState>,
  fetched: TileState[],
): Record<string, TileState> {
  const next: Record<string, TileState> = { ...current }
  for (const s of fetched) {
    const c = next[s.id]
    if (!c || s.updated >= c.updated) next[s.id] = s
  }
  return next
}
