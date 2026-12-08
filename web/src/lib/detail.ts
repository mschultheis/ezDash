// Pure helpers of the tile detail view (range picker, tap target, graph check).
import type { TileDef } from './types'

/** Ranges of the detail view's picker. */
export const RANGES = ['1h', '6h', '24h', '7d', '30d'] as const
export type DetailRange = (typeof RANGES)[number]

/** Picker default when the tile's own range is not in RANGES. */
export const DEFAULT_RANGE: DetailRange = '6h'

const SECONDS: Record<DetailRange, number> = {
  '1h': 3600,
  '6h': 6 * 3600,
  '24h': 24 * 3600,
  '7d': 7 * 86400,
  '30d': 30 * 86400,
}

/** Range parameter of the API (Go duration, no day unit): 7d → 168h, 30d → 720h. */
export function apiRange(r: DetailRange): string {
  if (r === '7d') return '168h'
  if (r === '30d') return '720h'
  return r
}

/** Initial picker range: the tile's configured range if listed, else 6h. */
export function defaultRange(t: TileDef): DetailRange {
  return RANGES.find((r) => SECONDS[r] === t.range) ?? DEFAULT_RANGE
}

/**
 * The tile has a graph: timeseries, or a stat/list with sparkline. Mirrors the
 * server's graphBindings – the range API answers 4xx for all other tiles.
 */
export function hasGraph(t: TileDef): boolean {
  if (t.widget === 'timeseries') return t.series.length > 0
  return (t.widget === 'stat' || t.widget === 'list') && t.sparkline && t.values.length > 0
}

/**
 * A tap/click on this element opens the detail view: not inside a link
 * (title/icon open the service), a button or a [data-no-detail] area.
 */
export function openDetailFromTap(target: Element): boolean {
  return target.closest('a, button, [data-no-detail]') === null
}
