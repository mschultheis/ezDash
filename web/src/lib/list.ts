import type { RangeResult, Status, TileDef, TileState, ValueState } from './types'

export interface Row {
  label: string
  value: number | null
  text?: string
  unit: string
  decimals?: number
  status: Status
  /** [timestamps, values] for the sparkline column */
  spark: [number[], (number | null)[]] | null
}

/** Rows of a list tile; the sparkline of a row is the range series with the exact same label. */
export function listRows(tile: TileDef, state: TileState | undefined, range: RangeResult | null): Row[] {
  const values: ValueState[] = state?.values?.length
    ? state.values
    : tile.values.map((v) => ({ ...v, value: null, status: 'unknown' as Status }))
  return values.map((v) => {
    const i = range ? range.labels.indexOf(v.label) : -1
    const row: Row = {
      label: v.label,
      value: v.value,
      unit: v.unit,
      status: v.status,
      spark: range && i >= 0 && range.data[i + 1] ? [range.data[0] as number[], range.data[i + 1]] : null,
    }
    if (v.text !== undefined) row.text = v.text
    if (v.decimals !== undefined) row.decimals = v.decimals
    return row
  })
}

export const ROW_HEIGHT = 22
const TILE_ROW = 74
const GAP = 8
/** header and padding inside a tile */
const CHROME = 30

/**
 * How many of n rows fit into a tile of h grid rows. When they do not all fit,
 * the last visible slot is given to the "+N" footer.
 */
export function visibleRows(h: number, n: number): { shown: number; hidden: number } {
  const avail = h * TILE_ROW + (h - 1) * GAP - CHROME
  const fit = Math.max(1, Math.floor(avail / ROW_HEIGHT))
  if (n <= fit) return { shown: n, hidden: 0 }
  return { shown: fit - 1, hidden: n - fit + 1 }
}
