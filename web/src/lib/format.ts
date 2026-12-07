import { uiLocale } from './locale'

export interface Formatted {
  text: string
  unit: string
}

const DASH = '–'

/**
 * A unit ladder: units[i] is worth factors[i] base units and is used from a
 * raw magnitude of thresholds[i] on.
 */
interface Ladder {
  units: string[]
  factors: number[]
  thresholds: number[]
}

function powers(base: number, units: string[]): Ladder {
  const factors = units.map((_, i) => base ** i)
  return { units, factors, thresholds: factors }
}

const SCALES: Record<string, Ladder> = {
  bbytes: powers(1024, ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']),
  bytes: powers(1000, ['B', 'kB', 'MB', 'GB', 'TB']),
  'bit/s': powers(1000, ['bit/s', 'kbit/s', 'Mbit/s', 'Gbit/s', 'Tbit/s']),
  'B/s': powers(1000, ['B/s', 'kB/s', 'MB/s', 'GB/s']),
}

const DURATION: Ladder = {
  units: ['s', 'min', 'h', 'd'],
  factors: [1, 60, 3600, 86400],
  thresholds: [0, 60, 3600, 86400],
}

/** Unitless values: plain below 10,000, then k, from 1,000,000 M. */
const PLAIN: Ladder = {
  units: ['', 'k', 'M'],
  factors: [1, 1e3, 1e6],
  thresholds: [0, 1e4, 1e6],
}

function defaultDecimals(v: number): number {
  const a = Math.abs(v)
  return a >= 100 ? 0 : a >= 10 ? 1 : 2
}

function resolveLocale(locale?: string): string {
  const l = locale ?? uiLocale()
  try {
    Intl.NumberFormat.supportedLocalesOf(l)
    return l
  } catch {
    return 'en'
  }
}

/** Rounds half away from zero, like Intl.NumberFormat. */
function round(v: number, d: number): number {
  const p = 10 ** d
  return (Math.sign(v) * Math.round(Math.abs(v) * p)) / p
}

/**
 * Picks the unit for v and the decimals, then rounds; if the rounded value
 * reaches the next unit's threshold (999.6 kbit/s → 1,000), moves up a unit.
 */
function onLadder(v: number, l: Ladder, decimals?: number): { v: number; unit: string; d: number } {
  const a = Math.abs(v)
  let i = 0
  while (i < l.units.length - 1 && a >= l.thresholds[i + 1]) i++
  for (;;) {
    const x = v / l.factors[i]
    const d = decimals ?? defaultDecimals(x)
    const r = round(x, d)
    if (i < l.units.length - 1 && Math.abs(r) * l.factors[i] >= l.thresholds[i + 1]) {
      i++
      continue
    }
    return { v: x, unit: l.units[i], d }
  }
}

function num(v: number, d: number, locale?: string): string {
  return new Intl.NumberFormat(resolveLocale(locale), {
    maximumFractionDigits: d,
    minimumFractionDigits: 0,
  }).format(v)
}

/**
 * Formats v in unit with auto-scaling. locale defaults to the UI locale
 * (document language), like all other UI text.
 */
export function formatValue(
  v: number | null,
  unit: string,
  decimals?: number,
  locale?: string,
): Formatted {
  if (v === null || v === undefined || !Number.isFinite(v)) return { text: DASH, unit }

  const ladder = unit in SCALES ? SCALES[unit] : unit === 's' ? DURATION : unit === '' ? PLAIN : null
  const out = ladder ? onLadder(v, ladder, decimals) : { v, unit, d: decimals ?? defaultDecimals(v) }
  return { text: num(out.v, out.d, locale), unit: out.unit }
}
