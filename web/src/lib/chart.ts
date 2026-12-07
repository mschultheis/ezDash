// Shared uPlot plumbing for AreaChart and Sparkline: theme colours, gradient
// fills, aligned data and a resize-aware mount.
import uPlot from 'uplot'
import { cssVar, withAlpha } from './color'
import { formatValue } from './format'

export type Series = (number | null)[]

/** Concrete colour of chart series i (uPlot draws on canvas, CSS vars do not work there). */
export function seriesColor(i: number): string {
  return cssVar(`--ez-chart-${(i % 6) + 1}`) || cssVar('--ez-text')
}

export function themeColors() {
  return {
    line: cssVar('--ez-line'),
    muted: cssVar('--ez-muted'),
    font: cssVar('--ez-font') || 'sans-serif',
  }
}

/** Vertical gradient from the series colour at `alpha` (top) to transparent (bottom). */
export function gradientFill(color: string, alpha = 0.35) {
  return (u: uPlot) => {
    const { top, height } = u.bbox
    const g = u.ctx.createLinearGradient(0, top, 0, top + Math.max(1, height))
    g.addColorStop(0, withAlpha(color, alpha))
    g.addColorStop(1, withAlpha(color, 0))
    return g
  }
}

/** RangeResult.data → uPlot.AlignedData (timestamps are never null). */
export function aligned(data: Series[]): uPlot.AlignedData {
  const [x, ...ys] = data
  return [(x ?? []).map((t) => t ?? 0), ...ys] as unknown as uPlot.AlignedData
}

/** Compact y-axis label: "200M", "45%", "1.2k". */
export function axisValue(v: number, unit: string): string {
  const f = formatValue(v, unit, Math.abs(v) < 10 && v !== 0 ? 1 : 0)
  if (f.unit === '%') return `${f.text}%`
  const prefix = f.unit.length > 1 && 'kKMGTP'.includes(f.unit[0]) ? f.unit[0] : ''
  if (f.unit === 'k' || f.unit === 'M') return f.text + f.unit
  return f.text + prefix
}

/** UI locale for dates: the document language (index.html: de), not the browser's. */
export function uiLocale(): string {
  return (typeof document !== 'undefined' && document.documentElement.lang) || 'de'
}

/**
 * Formatter for chart times, always 24 h: HH:MM for ranges up to 36 h, else
 * day.month; `tooltip` adds the weekday to HH:MM.
 */
export function timeFormat(spanSec: number, tooltip = false, locale = uiLocale()): Intl.DateTimeFormat {
  const opts: Intl.DateTimeFormatOptions = tooltip
    ? { weekday: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }
    : spanSec > 36 * 3600
      ? { day: 'numeric', month: 'numeric' }
      : { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }
  return new Intl.DateTimeFormat(locale, opts)
}

/** Time tick labels for uPlot's x axis. */
export function timeValues(u: uPlot, splits: number[]): string[] {
  const xs = u.data[0]
  const span = xs.length > 1 ? Number(xs[xs.length - 1]) - Number(xs[0]) : 0
  const fmt = timeFormat(span)
  return splits.map((s) => fmt.format(new Date(s * 1000)))
}

/** y range including 0 for non-negative data, with a little headroom. */
export function yRange(_u: uPlot, min: number | null, max: number | null): uPlot.Range.MinMax {
  if (min == null || max == null || !Number.isFinite(min) || !Number.isFinite(max)) return [0, 1]
  const lo = Math.min(0, min)
  const hi = max > lo ? max + (max - lo) * 0.1 : lo + 1
  return [lo, hi]
}

export interface Mounted {
  setData(d: uPlot.AlignedData): void
  destroy(): void
  readonly plot: uPlot
}

/** Creates a uPlot sized to `el` and keeps it sized with a ResizeObserver. */
export function mountChart(
  el: HTMLElement,
  opts: Omit<uPlot.Options, 'width' | 'height'>,
  data: uPlot.AlignedData,
): Mounted {
  const size = () => ({
    width: Math.max(10, Math.floor(el.clientWidth)),
    height: Math.max(10, Math.floor(el.clientHeight)),
  })
  const plot = new uPlot({ ...opts, ...size() }, data, el)
  let frame = 0
  const ro = new ResizeObserver(() => {
    cancelAnimationFrame(frame)
    frame = requestAnimationFrame(() => {
      const s = size()
      if (s.width !== plot.width || s.height !== plot.height) plot.setSize(s)
    })
  })
  ro.observe(el)
  return {
    plot,
    setData: (d) => plot.setData(d),
    destroy() {
      cancelAnimationFrame(frame)
      ro.disconnect()
      plot.destroy()
    },
  }
}

/** True on devices with a precise hovering pointer (desktop): only there the cursor is shown. */
export function canHover(): boolean {
  return typeof matchMedia === 'function' && matchMedia('(hover: hover) and (pointer: fine)').matches
}
