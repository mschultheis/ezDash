// Small rune-based helpers used by components. Call them during component init.
import { getRange } from './api'
import { Throttled } from './throttle'
import type { RangeResult, TileDef } from './types'

/** A clock that ticks every `ms` milliseconds. */
export function useNow(ms: number) {
  let now = $state(Date.now())
  $effect(() => {
    const t = setInterval(() => (now = Date.now()), ms)
    return () => clearInterval(t)
  })
  return {
    get now() {
      return now
    },
  }
}

export const RANGE_REFRESH_MS = 15000

/** Range parameter of a tile: its configured range, else the widget default. */
export function rangeParam(t: TileDef): string {
  if (t.range > 0) return `${t.range}s`
  return t.widget === 'timeseries' ? '6h' : '1h'
}

/**
 * Graph data of a tile: loaded on mount, reloaded whenever `updated()` changes
 * but at most every 15 s, aborted on unmount. With `range()` (detail view) the
 * range is selectable: a change reloads at once and drops a pending load.
 */
export function useRange(tile: TileDef, updated: () => number | undefined, range?: () => string) {
  let data: RangeResult | null = $state(null)
  let error: string | null = $state(null)
  const id = tile.id
  const fixed = rangeParam(tile)
  const make = (rng: string) =>
    new Throttled(async (signal) => {
      try {
        const r = await getRange(id, rng, signal)
        if (!signal.aborted) {
          data = r
          error = null
        }
      } catch (e) {
        if (!signal.aborted) error = e instanceof Error ? e.message : String(e)
      }
    }, RANGE_REFRESH_MS)
  let current = range ? '' : fixed
  let loader = range ? null : make(fixed)
  $effect(() => {
    updated()
    const rng = range ? range() : fixed
    if (rng !== current || !loader) {
      loader?.dispose()
      // Another range: never show the old graph under the new choice.
      if (current) {
        data = null
        error = null
      }
      current = rng
      loader = make(rng)
    }
    loader.trigger()
  })
  $effect(() => () => loader?.dispose())
  return {
    get data() {
      return data
    },
    get error() {
      return error
    },
  }
}
