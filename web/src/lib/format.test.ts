import { expect, test } from 'vitest'
import { formatValue } from './format'

const f = (v: number | null, u: string, d?: number) => formatValue(v, u, d, 'en')

test('null shows dash', () => expect(f(null, 'bit/s').text).toBe('–'))
test('bit/s scales', () => expect(f(182_500_000, 'bit/s', 0)).toEqual({ text: '183', unit: 'Mbit/s' }))
test('bit/s small and large', () => {
  expect(f(500, 'bit/s', 0)).toEqual({ text: '500', unit: 'bit/s' })
  expect(f(2_000_000_000, 'bit/s', 1)).toEqual({ text: '2', unit: 'Gbit/s' })
  expect(f(3e12, 'bit/s', 0)).toEqual({ text: '3', unit: 'Tbit/s' })
})
test('bbytes', () => expect(f(8.1 * 1024 ** 4, 'bbytes', 1)).toEqual({ text: '8.1', unit: 'TiB' }))
test('bbytes steps', () => {
  expect(f(1024, 'bbytes', 0)).toEqual({ text: '1', unit: 'KiB' })
  expect(f(3 * 1024 ** 2, 'bbytes', 0)).toEqual({ text: '3', unit: 'MiB' })
  expect(f(2 * 1024 ** 5, 'bbytes', 0)).toEqual({ text: '2', unit: 'PiB' })
})
test('bytes 1000-based', () => {
  expect(f(1500, 'bytes', 1)).toEqual({ text: '1.5', unit: 'kB' })
  expect(f(2e12, 'bytes', 0)).toEqual({ text: '2', unit: 'TB' })
})
test('B/s', () => {
  expect(f(5_000_000, 'B/s', 0)).toEqual({ text: '5', unit: 'MB/s' })
  expect(f(12, 'B/s', 0)).toEqual({ text: '12', unit: 'B/s' })
})
test('duration', () => expect(f(1_209_600, 's')).toEqual({ text: '14', unit: 'd' }))
test('duration steps', () => {
  expect(f(45, 's')).toEqual({ text: '45', unit: 's' })
  expect(f(720, 's')).toEqual({ text: '12', unit: 'min' })
  expect(f(3 * 3600, 's')).toEqual({ text: '3', unit: 'h' })
})
test('percent', () => expect(f(61.4, '%', 0)).toEqual({ text: '61', unit: '%' }))
test('default decimals by magnitude', () => {
  expect(f(123.456, '%')).toEqual({ text: '123', unit: '%' })
  expect(f(12.345, '%')).toEqual({ text: '12.3', unit: '%' })
  expect(f(1.2345, '%')).toEqual({ text: '1.23', unit: '%' })
})
test('explicit decimals override default', () => {
  expect(f(1.2345, '%', 0)).toEqual({ text: '1', unit: '%' })
  expect(f(123.456, '%', 2)).toEqual({ text: '123.46', unit: '%' })
})
test('empty unit k/M prefix from 10000', () => {
  expect(f(9999, '')).toEqual({ text: '9,999', unit: '' })
  expect(f(12_500, '')).toEqual({ text: '12.5', unit: 'k' })
  expect(f(3_200_000, '')).toEqual({ text: '3.2', unit: 'M' })
})
test('unknown unit passes through', () => {
  expect(f(21.5, '°C')).toEqual({ text: '21.5', unit: '°C' })
  expect(f(1_000_000, 'req/s', 0)).toEqual({ text: '1,000,000', unit: 'req/s' })
})
test('negative values', () => expect(f(-1500, 'bytes', 1)).toEqual({ text: '-1.5', unit: 'kB' }))

test('rounding at a unit boundary moves up a unit', () => {
  expect(f(999_600, 'bit/s')).toEqual({ text: '1', unit: 'Mbit/s' })
  expect(f(59.6, 's', 0)).toEqual({ text: '1', unit: 'min' })
  expect(f(59.996, 's')).toEqual({ text: '1', unit: 'min' })
  expect(f(3599.6, 's', 0)).toEqual({ text: '1', unit: 'h' })
  expect(f(1023.6, 'bbytes')).toEqual({ text: '1', unit: 'KiB' })
  expect(f(9999.6, '')).toEqual({ text: '10', unit: 'k' })
  expect(f(999_999.6, '')).toEqual({ text: '1', unit: 'M' })
  expect(f(-999_600, 'bit/s')).toEqual({ text: '-1', unit: 'Mbit/s' })
})
test('no move up when rounding stays below the boundary', () => {
  expect(f(999.4, 'bit/s')).toEqual({ text: '999', unit: 'bit/s' })
  expect(f(59.4, 's', 0)).toEqual({ text: '59', unit: 's' })
  expect(f(9999.4, '')).toEqual({ text: '9,999', unit: '' })
})
test('default locale is the UI locale, not the browser language', () => {
  document.documentElement.lang = 'de'
  expect(formatValue(1234.5, '%', 1)).toEqual({ text: '1.234,5', unit: '%' })
  document.documentElement.lang = ''
  expect(formatValue(1234.5, '%', 1).text).toBe('1.234,5')
  document.documentElement.lang = 'en'
  expect(formatValue(1234.5, '%', 1).text).toBe('1,234.5')
  document.documentElement.lang = ''
})
