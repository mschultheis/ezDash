import { expect, test } from 'vitest'
import { safeHref } from './href'

test('http and https pass', () => {
  expect(safeHref('https://nas.example/x?y=1')).toBe('https://nas.example/x?y=1')
  expect(safeHref(' HTTP://a.example ')).toBe('http://a.example/')
})
test('script and other schemes are dropped', () => {
  expect(safeHref('javascript:alert(1)')).toBe('')
  expect(safeHref(' JavaScript:alert(1)')).toBe('')
  expect(safeHref('java\tscript:alert(1)')).toBe('')
  expect(safeHref('data:text/html,<script>alert(1)</script>')).toBe('')
  expect(safeHref('vbscript:x')).toBe('')
})
test('relative and empty are dropped', () => {
  expect(safeHref('/admin')).toBe('')
  expect(safeHref('')).toBe('')
  expect(safeHref(undefined)).toBe('')
})
