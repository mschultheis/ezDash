/** Parses #rgb, #rrggbb, #rrggbbaa or rgb()/rgba() into [r, g, b]; null otherwise. */
export function parseColor(c: string): [number, number, number] | null {
  const s = c.trim().toLowerCase()
  let m = /^#([0-9a-f]{3})$/.exec(s)
  if (m) return [...m[1]].map((h) => parseInt(h + h, 16)) as [number, number, number]
  m = /^#([0-9a-f]{6})([0-9a-f]{2})?$/.exec(s)
  if (m) {
    const n = parseInt(m[1], 16)
    return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
  }
  m = /^rgba?\(\s*([\d.]+)[\s,]+([\d.]+)[\s,]+([\d.]+)/.exec(s)
  if (m) return [Number(m[1]), Number(m[2]), Number(m[3])]
  return null
}

/** The colour with the given alpha as rgba(); unparseable colours are returned unchanged. */
export function withAlpha(c: string, a: number): string {
  const rgb = parseColor(c)
  return rgb ? `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${a})` : c
}

/** Reads a CSS custom property from the root element (uPlot needs concrete colours). */
export function cssVar(name: string): string {
  if (typeof document === 'undefined') return ''
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim()
}
