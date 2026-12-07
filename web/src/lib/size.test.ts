import { expect, test } from 'vitest'
import { mobileSpan } from './size'

test('mobileSpan', () => {
  expect(mobileSpan(1)).toBe(1)
  expect(mobileSpan(2)).toBe(1)
  expect(mobileSpan(3)).toBe(2)
  expect(mobileSpan(8)).toBe(2)
})
