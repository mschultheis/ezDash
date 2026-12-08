import { describe, expect, it } from 'vitest'
import { reloadTheme, syncThemeMeta, themeHref, themeParam } from './theme'

function doc(): Document {
  const d = document.implementation.createHTMLDocument('t')
  d.head.innerHTML =
    '<meta name="theme-color" content="#000"><meta name="color-scheme" content="dark">' +
    '<link id="ez-theme" rel="stylesheet" href="/api/theme.css">' +
    '<link id="ez-custom" rel="stylesheet" href="/api/custom.css">'
  return d
}

describe('themeParam', () => {
  it('accepts a plain name', () => expect(themeParam('?theme=daylight')).toBe('daylight'))
  it('rejects path tricks', () => expect(themeParam('?theme=../x')).toBeNull())
  it('rejects too long and upper case', () => {
    expect(themeParam('?theme=' + 'a'.repeat(65))).toBeNull()
    expect(themeParam('?theme=Day')).toBeNull()
  })
  it('is null without the parameter', () => {
    expect(themeParam('')).toBeNull()
    expect(themeParam('?x=1')).toBeNull()
  })
})

describe('themeHref', () => {
  it('without name', () => expect(themeHref(null, 3)).toBe('/api/theme.css?v=3'))
  it('with name', () => expect(themeHref('daylight', 4)).toBe('/api/theme.css?name=daylight&v=4'))
})

describe('reloadTheme', () => {
  it('updates both links and bumps v', () => {
    const d = doc()
    reloadTheme(d)
    const t1 = d.getElementById('ez-theme')!.getAttribute('href')!
    const c1 = d.getElementById('ez-custom')!.getAttribute('href')!
    expect(t1).toMatch(/^\/api\/theme\.css\?v=\d+$/)
    expect(c1).toMatch(/^\/api\/custom\.css\?v=\d+$/)
    reloadTheme(d)
    const v = (h: string) => Number(h.split('v=')[1])
    expect(v(d.getElementById('ez-theme')!.getAttribute('href')!)).toBeGreaterThan(v(t1))
    expect(v(d.getElementById('ez-custom')!.getAttribute('href')!)).toBeGreaterThan(v(c1))
  })
})

describe('syncThemeMeta', () => {
  it('copies --ez-page and color-scheme into the meta tags', () => {
    const d = doc()
    d.documentElement.style.setProperty('--ez-page', '#fafafa')
    d.documentElement.style.setProperty('color-scheme', 'light')
    syncThemeMeta(d)
    expect(d.querySelector('meta[name="theme-color"]')!.getAttribute('content')).toBe('#fafafa')
    expect(d.querySelector('meta[name="color-scheme"]')!.getAttribute('content')).toBe('light')
  })
})
