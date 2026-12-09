import { afterEach, expect, test } from 'vitest'
import { configLocale, fieldLabel, getLocale, intlLocale, userLocale } from './i18n'
import { S, ago } from './strings'
import { S4 } from './strings_m4'
import { S5 } from './strings_m5'

afterEach(() => {
  document.documentElement.dataset.language = 'de'
  localStorage.clear()
  history.replaceState(null, '', '/')
})

test('the configured language decides when the user chose none', () => {
  document.documentElement.dataset.language = 'en'
  expect(configLocale()).toBe('en')
  expect(getLocale()).toBe('en')
  document.documentElement.dataset.language = 'de'
  expect(getLocale()).toBe('de')
})

test('without configuration the browser language decides, English as fallback', () => {
  delete document.documentElement.dataset.language
  expect(configLocale()).toBeUndefined()
  expect(getLocale()).toBe('en') // jsdom browser language: en-US
})

test('?lang= overrides the configuration and is remembered; ?lang=auto forgets it', () => {
  document.documentElement.dataset.language = 'de'
  history.replaceState(null, '', '/?lang=en')
  expect(getLocale()).toBe('en')
  history.replaceState(null, '', '/')
  expect(getLocale()).toBe('en') // remembered
  expect(userLocale('?lang=auto')).toBeUndefined()
  expect(getLocale()).toBe('de')
  expect(userLocale('?lang=fr')).toBeUndefined() // unsupported values are ignored
})

test('English and German texts, with plurals', () => {
  document.documentElement.dataset.language = 'en'
  expect(S.warnings(1)).toBe('1 warning')
  expect(S.warnings(3)).toBe('3 warnings')
  expect(S.errors(2)).toBe('2 failures')
  expect(S.status.warn).toBe('Warning')
  expect(ago(5000)).toBe('5 s ago')
  expect(S4.save).toBe('Save')
  expect(S5.ranges['7d']).toBe('7 days')
  expect(S4.secretOnly).toContain('${EZDASH_SECRET_NAME}')
  document.documentElement.dataset.language = 'de'
  expect(S.warnings(1)).toBe('1 Warnung')
  expect(S.warnings(3)).toBe('3 Warnungen')
  expect(ago(5000)).toBe('vor 5 s')
  expect(S4.save).toBe('Speichern')
  expect(S5.ranges['7d']).toBe('7 Tage')
})

test('editor field labels are translated from the English schema label', () => {
  document.documentElement.dataset.language = 'de'
  expect(fieldLabel('Warning threshold')).toBe('Warnschwelle')
  expect(fieldLabel('Search URL (with {q})')).toBe('Such-URL (mit {q})')
  expect(fieldLabel('Something new')).toBe('Something new')
  document.documentElement.dataset.language = 'en'
  expect(fieldLabel('Warning threshold')).toBe('Warning threshold')
})

test('number and date formats use the browser region when it matches the UI language', () => {
  expect(intlLocale('en', ['en-GB', 'de-DE'])).toBe('en-GB')
  expect(intlLocale('de', ['en-GB', 'de-AT'])).toBe('de-AT')
  expect(intlLocale('de', ['en-US'])).toBe('de-DE')
  expect(intlLocale('en', [])).toBe('en-US')
})
