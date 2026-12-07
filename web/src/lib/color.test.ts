import { expect, test } from 'vitest'
import { parseColor, withAlpha } from './color'

test('parses hex forms', () => {
  expect(parseColor('#7aa7ff')).toEqual([122, 167, 255])
  expect(parseColor('#fff')).toEqual([255, 255, 255])
  expect(parseColor(' #7AA7FF80 ')).toEqual([122, 167, 255])
})
test('parses rgb()', () => {
  expect(parseColor('rgb(1, 2, 3)')).toEqual([1, 2, 3])
  expect(parseColor('rgba(1 2 3 / 50%)')).toEqual([1, 2, 3])
})
test('withAlpha', () => {
  expect(withAlpha('#5cd38e', 0.35)).toBe('rgba(92, 211, 142, 0.35)')
  expect(withAlpha('hotpink', 0.5)).toBe('hotpink')
})
