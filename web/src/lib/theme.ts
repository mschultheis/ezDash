// Theme loading: stylesheet links, live reload and browser chrome colours.

let bust = 0

/** `?theme=<name>` from a query string; only plain names, else null. */
export function themeParam(search: string): string | null {
  const v = new URLSearchParams(search).get('theme')
  return v !== null && /^[a-z0-9-]{1,64}$/.test(v) ? v : null
}

export function themeHref(name: string | null, bust: number): string {
  return name ? `/api/theme.css?name=${encodeURIComponent(name)}&v=${bust}` : `/api/theme.css?v=${bust}`
}

/** Reload theme.css and custom.css (cache-busted), then refresh the meta tags. */
export function reloadTheme(doc: Document = document): void {
  const v = Math.max(++bust, Date.now())
  bust = v
  const theme = doc.getElementById('ez-theme')
  const custom = doc.getElementById('ez-custom')
  const name = themeParam(doc.defaultView?.location.search ?? location.search)
  const sync = () => syncThemeMeta(doc)
  if (theme) {
    theme.addEventListener('load', sync, { once: true })
    theme.addEventListener('error', sync, { once: true })
    theme.setAttribute('href', themeHref(name, v))
  }
  if (custom) {
    custom.addEventListener('load', sync, { once: true })
    custom.addEventListener('error', sync, { once: true })
    custom.setAttribute('href', `/api/custom.css?v=${v}`)
  }
  sync()
}

/** Mirror --ez-page and color-scheme into <meta theme-color> and <meta color-scheme>. */
export function syncThemeMeta(doc: Document = document): void {
  const root = doc.documentElement
  const cs = (doc.defaultView ?? window).getComputedStyle(root)
  const page = (cs.getPropertyValue('--ez-page') || root.style.getPropertyValue('--ez-page')).trim()
  const scheme = (cs.getPropertyValue('color-scheme') || root.style.getPropertyValue('color-scheme')).trim()
  if (page) doc.querySelector('meta[name="theme-color"]')?.setAttribute('content', page)
  if (scheme) doc.querySelector('meta[name="color-scheme"]')?.setAttribute('content', scheme)
}
