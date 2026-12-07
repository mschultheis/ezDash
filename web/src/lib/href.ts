/**
 * Returns the link if it is an absolute http(s) URL, else ''. Defence in depth:
 * the config loader already rejects other schemes (javascript:, data:, ...).
 */
export function safeHref(h: string | null | undefined): string {
  if (!h) return ''
  try {
    const u = new URL(h.trim())
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.href : ''
  } catch {
    return ''
  }
}
