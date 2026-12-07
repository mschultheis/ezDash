export interface Formatted {
  text: string
  unit: string
}

const DASH = '–'

interface Scale {
  base: number
  units: string[]
}

const SCALES: Record<string, Scale> = {
  bbytes: { base: 1024, units: ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'] },
  bytes: { base: 1000, units: ['B', 'kB', 'MB', 'GB', 'TB'] },
  'bit/s': { base: 1000, units: ['bit/s', 'kbit/s', 'Mbit/s', 'Gbit/s', 'Tbit/s'] },
  'B/s': { base: 1000, units: ['B/s', 'kB/s', 'MB/s', 'GB/s'] },
}

function defaultDecimals(v: number): number {
  const a = Math.abs(v)
  return a >= 100 ? 0 : a >= 10 ? 1 : 2
}

function resolveLocale(locale?: string): string {
  const l = locale ?? (typeof navigator !== 'undefined' ? navigator.language : undefined)
  if (!l) return 'en'
  try {
    Intl.NumberFormat.supportedLocalesOf(l)
    return l
  } catch {
    return 'en'
  }
}

function num(v: number, decimals: number | undefined, locale?: string): string {
  const d = decimals ?? defaultDecimals(v)
  return new Intl.NumberFormat(resolveLocale(locale), {
    maximumFractionDigits: d,
    minimumFractionDigits: 0,
  }).format(v)
}

function scaled(v: number, s: Scale): { v: number; unit: string } {
  let i = 0
  while (Math.abs(v) >= s.base && i < s.units.length - 1) {
    v /= s.base
    i++
  }
  return { v, unit: s.units[i] }
}

function duration(v: number): { v: number; unit: string } {
  const a = Math.abs(v)
  if (a >= 86400) return { v: v / 86400, unit: 'd' }
  if (a >= 3600) return { v: v / 3600, unit: 'h' }
  if (a >= 60) return { v: v / 60, unit: 'min' }
  return { v, unit: 's' }
}

export function formatValue(
  v: number | null,
  unit: string,
  decimals?: number,
  locale?: string,
): Formatted {
  if (v === null || v === undefined || !Number.isFinite(v)) return { text: DASH, unit }

  let out: { v: number; unit: string }
  if (unit in SCALES) out = scaled(v, SCALES[unit])
  else if (unit === 's') out = duration(v)
  else if (unit === '') {
    const a = Math.abs(v)
    if (a >= 1e6) out = { v: v / 1e6, unit: 'M' }
    else if (a >= 10_000) out = { v: v / 1e3, unit: 'k' }
    else out = { v, unit: '' }
  } else out = { v, unit }

  return { text: num(out.v, decimals, locale), unit: out.unit }
}
