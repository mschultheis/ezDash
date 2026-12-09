import { intlLocale } from './i18n'

/** Locale tag for numbers and dates: follows the UI language (see lib/i18n.ts). */
export function uiLocale(): string {
  return intlLocale()
}
