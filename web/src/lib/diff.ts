// Line diff for the history and conflict views (LCS over lines).

export interface DiffLine {
  /** ' ' unchanged, '-' only in a, '+' only in b */
  op: ' ' | '+' | '-'
  text: string
}

/**
 * From DIFF_LIMIT x DIFF_LIMIT lines (after removing the common prefix and
 * suffix) the LCS table gets too big: the differing middle is shown as all
 * removed, then all added.
 */
export const DIFF_LIMIT = 2000

/** Lines of s; CRLF counts as LF and a final newline adds no empty line. */
function lines(s: string): string[] {
  if (s === '') return []
  const out = s.replace(/\r\n/g, '\n').split('\n')
  if (out[out.length - 1] === '') out.pop()
  return out
}

/** True if a and b differ only in CRLF/LF or a final line break. */
export function lineEndingOnly(a: string, b: string): boolean {
  if (a === b) return false
  const norm = (s: string) => s.replace(/\r\n/g, '\n').replace(/\n$/, '')
  return norm(a) === norm(b)
}

export function lineDiff(a: string, b: string): DiffLine[] {
  const x = lines(a)
  const y = lines(b)
  let pre = 0
  while (pre < x.length && pre < y.length && x[pre] === y[pre]) pre++
  let suf = 0
  while (suf < x.length - pre && suf < y.length - pre && x[x.length - 1 - suf] === y[y.length - 1 - suf]) suf++

  const out: DiffLine[] = x.slice(0, pre).map((text) => ({ op: ' ', text }))
  const xs = x.slice(pre, x.length - suf)
  const ys = y.slice(pre, y.length - suf)
  const n = xs.length
  const m = ys.length

  if (n * m >= DIFF_LIMIT * DIFF_LIMIT) {
    for (const text of xs) out.push({ op: '-', text })
    for (const text of ys) out.push({ op: '+', text })
  } else {
    // t[i*(m+1)+j]: LCS length of xs[i:] and ys[j:]
    const w = m + 1
    const t = new Uint16Array((n + 1) * w)
    for (let i = n - 1; i >= 0; i--)
      for (let j = m - 1; j >= 0; j--)
        t[i * w + j] = xs[i] === ys[j] ? t[(i + 1) * w + j + 1] + 1 : Math.max(t[(i + 1) * w + j], t[i * w + j + 1])
    let i = 0
    let j = 0
    while (i < n && j < m) {
      if (xs[i] === ys[j]) {
        out.push({ op: ' ', text: xs[i] })
        i++
        j++
      } else if (t[(i + 1) * w + j] >= t[i * w + j + 1]) out.push({ op: '-', text: xs[i++] })
      else out.push({ op: '+', text: ys[j++] })
    }
    while (i < n) out.push({ op: '-', text: xs[i++] })
    while (j < m) out.push({ op: '+', text: ys[j++] })
  }

  for (const text of x.slice(x.length - suf)) out.push({ op: ' ', text })
  return out
}
