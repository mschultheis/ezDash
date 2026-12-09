import { expect, test, vi } from 'vitest'

// uPlot queries matchMedia at import time; jsdom has none.
vi.hoisted(() => {
  if (typeof globalThis.matchMedia !== 'function') {
    globalThis.matchMedia = ((q: string) => ({
      matches: false,
      media: q,
      addEventListener() {},
      removeEventListener() {},
    })) as unknown as typeof matchMedia
  }
})
import { axisValue, timeFormat, uiLocale } from './chart'

const evening = new Date(2026, 11, 7, 18, 5)
const morning = new Date(2026, 11, 7, 6, 0)

test('ui locale follows the UI language', () => {
  document.documentElement.dataset.language = 'de'
  expect(uiLocale()).toMatch(/^de/)
  document.documentElement.dataset.language = 'en'
  expect(uiLocale()).toMatch(/^en/)
  document.documentElement.dataset.language = 'de'
})
test('axis times are 24 h without AM/PM, even for an en locale', () => {
  expect(timeFormat(6 * 3600, false, 'de').format(morning)).toBe('06:00')
  expect(timeFormat(6 * 3600, false, 'de').format(evening)).toBe('18:05')
  expect(timeFormat(6 * 3600, false, 'en-US').format(evening)).toBe('18:05')
})
test('long ranges show day.month in the ui locale', () => {
  expect(timeFormat(3 * 86400, false, 'de').format(evening)).toBe('7.12.')
})
test('tooltip time has weekday and 24 h', () => {
  expect(timeFormat(0, true, 'de').format(evening)).toMatch(/^Mo\.?,? 18:05$/)
})
test('compact axis values', () => {
  expect(axisValue(200e6, 'bit/s')).toBe('200M')
  expect(axisValue(45, '%')).toBe('45%')
})
