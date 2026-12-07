// Pure mapping of a RangeResult onto chart columns. The server emits one
// column per returned series (several per binding are possible, a binding
// without series gets one all-null column), so the chart follows the result's
// labels/units rather than the tile's bindings.
import type { RangeResult } from './types'

export type Column = (number | null)[]

export interface ChartColumn {
  label: string
  unit: string
  /** last non-null value of the column, null if none */
  last: number | null
}

export interface ChartModel {
  columns: ChartColumn[]
  /** [timestamps, ...one array per column], always columns.length + 1 long */
  data: Column[]
  /** true when the columns line up 1:1 with the tile's bindings */
  perBinding: boolean
  /** a result was loaded but holds no single value */
  empty: boolean
}

export function lastValue(col: Column | undefined): number | null {
  if (!col) return null
  for (let k = col.length - 1; k >= 0; k--) {
    const v = col[k]
    if (v != null) return v
  }
  return null
}

/**
 * Builds the chart model from a range result. Before a result is loaded the
 * columns are the bindings themselves (no data, not empty).
 */
export function chartModel(res: RangeResult | null, bindings: { label: string; unit: string }[]): ChartModel {
  if (!res || !Array.isArray(res.data) || res.data.length === 0) {
    return {
      columns: bindings.map((b) => ({ label: b.label, unit: b.unit, last: null })),
      data: [[], ...bindings.map(() => [])],
      perBinding: true,
      empty: res != null,
    }
  }
  const [ts, ...cols] = res.data
  const columns = cols.map((c, i) => ({
    label: res.labels?.[i] ?? '',
    unit: res.units?.[i] ?? '',
    last: lastValue(c),
  }))
  return {
    columns,
    data: [ts, ...cols],
    perBinding: columns.length === bindings.length,
    empty: ts.length === 0 || columns.every((c) => c.last == null),
  }
}
