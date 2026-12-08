import type { TileDef } from './types'

/** Widest viewport (CSS px) that still gets the compact phone layout; CSS uses 699.98px. */
export const COMPACT_MAX = 699.98

/** Tracks of the phone grid. */
export const MOBILE_COLS = 6

/** Narrowest viewport where small stat tiles still sit three to a row. */
const THREE_UP_MIN = 360

export interface MobileLayout {
  /** columns of the 6-track phone grid */
  span: number
  /** rows of the compact row height */
  rows: number
  /** not shown on phones */
  hide: boolean
}

/** Single-value stat in one column, without sparkline. */
function smallStat(t: TileDef): boolean {
  return t.widget === 'stat' && t.w === 1 && t.values.length <= 1 && !t.sparkline
}

/** Height cap on phones: stats one row, graphs at most two, lists at most three. */
function cappedRows(t: TileDef): number {
  switch (t.widget) {
    case 'stat':
    case 'status':
    case 'link':
      return 1
    case 'timeseries':
      return Math.min(t.h, 2)
    case 'list':
      return Math.min(t.h, 3)
    default:
      return t.h
  }
}

/** Placement of a tile in the phone grid at viewport width `width` (CSS px). */
export function mobileLayout(t: TileDef, width: number): MobileLayout {
  const m = t.mobile
  if (m?.hide) return { span: MOBILE_COLS, rows: 1, hide: true }
  if (m && m.w > 0) {
    return { span: Math.min(m.w, MOBILE_COLS), rows: Math.max(1, m.h || cappedRows(t)), hide: false }
  }
  const span = t.w >= 3 ? MOBILE_COLS : smallStat(t) && width >= THREE_UP_MIN ? 2 : 3
  return { span, rows: Math.max(1, cappedRows(t)), hide: false }
}
