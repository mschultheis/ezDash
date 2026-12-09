// UI language. Messages live in web/messages/<locale>.json and are compiled by
// Paraglide (vite plugin, `npm run i18n`) into src/paraglide/.
//
// The locale is resolved in this order (see `strategy` in vite.config.ts):
//   1. custom-user:   ?lang=<locale> in the address (remembered in localStorage;
//                     ?lang=auto forgets it), or the remembered choice
//   2. custom-config: ezdash.yaml `language:`, put into <html data-language> by the server
//   3. preferredLanguage: the browser languages
//   4. baseLocale:    English
import { m } from '../paraglide/messages.js'
import {
  defineCustomClientStrategy,
  getLocale,
  isLocale,
  locales,
  type Locale,
} from '../paraglide/runtime.js'

export { m, getLocale, locales, type Locale }

const STORE_KEY = 'ezdash.lang'

function stored(): string | undefined {
  try {
    return localStorage.getItem(STORE_KEY) ?? undefined
  } catch {
    return undefined // storage blocked (private mode, kiosk browsers)
  }
}

function store(v: string | null): void {
  try {
    if (v === null) localStorage.removeItem(STORE_KEY)
    else localStorage.setItem(STORE_KEY, v)
  } catch {
    /* not persisted: the choice then lasts for this page only */
  }
}

/** The locale picked by the user: ?lang= in the address, else the remembered one. */
export function userLocale(search: string = location.search): Locale | undefined {
  const q = new URLSearchParams(search).get('lang')
  if (q === 'auto') {
    store(null)
    return undefined
  }
  if (q && isLocale(q)) {
    store(q)
    return q
  }
  const s = stored()
  return s && isLocale(s) ? s : undefined
}

/** ezdash.yaml `language:` as delivered in <html data-language>. */
export function configLocale(): Locale | undefined {
  const v = typeof document !== 'undefined' ? document.documentElement.dataset.language : undefined
  return v && isLocale(v) ? v : undefined
}

// setLocale is a no-op: Paraglide calls it with the first resolved locale,
// which must not turn the browser language into a remembered user choice.
defineCustomClientStrategy('custom-user', {
  getLocale: () => userLocale(),
  setLocale: () => {},
})
defineCustomClientStrategy('custom-config', {
  getLocale: () => configLocale(),
  setLocale: () => {},
})

/** Default regions for number and date formats when the browser gives none for the UI language. */
const REGION: Record<Locale, string> = { en: 'en-US', de: 'de-DE' }

/**
 * BCP 47 tag for Intl number and date formats: the browser's own tag when it
 * is in the UI language (en-GB keeps the 24 h clock), else a default region.
 */
export function intlLocale(locale: Locale = getLocale(), browser: readonly string[] = navigatorLanguages()): string {
  const own = browser.find((t) => t.toLowerCase().split('-')[0] === locale)
  return own ?? REGION[locale]
}

function navigatorLanguages(): readonly string[] {
  if (typeof navigator === 'undefined') return []
  return navigator.languages?.length ? navigator.languages : navigator.language ? [navigator.language] : []
}

/** Applies the resolved locale to <html lang> (screen readers, hyphenation). */
export function applyDocumentLanguage(): void {
  document.documentElement.lang = getLocale()
}

/**
 * Translates an editor field label. The JSON schema carries English labels
 * (x-ezdash-label); a catalog entry field_<slug> translates them. Unknown
 * labels are shown as they are.
 */
export function fieldLabel(label: string): string {
  const key = 'field_' + label.toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '')
  const fn = (m as unknown as Record<string, (() => string) | undefined>)[key]
  return typeof fn === 'function' ? fn() : label
}
