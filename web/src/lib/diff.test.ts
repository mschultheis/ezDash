import { expect, test } from 'vitest'
import { DIFF_LIMIT, lineDiff, lineEndingOnly } from './diff'

const show = (a: string, b: string) => lineDiff(a, b).map((l) => l.op + l.text)

test('changed line in the middle', () => {
  expect(show('a\nb\nc', 'a\nx\nc')).toEqual([' a', '-b', '+x', ' c'])
})

test('identical texts: only context lines', () => {
  expect(show('a\nb', 'a\nb')).toEqual([' a', ' b'])
})

test('empty inputs', () => {
  expect(lineDiff('', '')).toEqual([])
  expect(show('', 'a\nb')).toEqual(['+a', '+b'])
  expect(show('a\nb', '')).toEqual(['-a', '-b'])
})

test('insertions and deletions at the edges', () => {
  expect(show('b\nc', 'a\nb\nc\nd')).toEqual(['+a', ' b', ' c', '+d'])
  expect(show('a\nb\nc\nd', 'b\nc')).toEqual(['-a', ' b', ' c', '-d'])
})

test('trailing newline does not add an empty line', () => {
  expect(show('a\n', 'a\n')).toEqual([' a'])
  expect(show('a\r\nb\r\n', 'a\nb\n')).toEqual([' a', ' b'])
})

test('large differing inputs fall back to all removed, then all added', () => {
  // a and b share every other line (not the first or last), so an LCS diff
  // would interleave them.
  const shared = (i: number) => i % 2 === 1 && i < DIFF_LIMIT - 1
  const a = Array.from({ length: DIFF_LIMIT }, (_, i) => (shared(i) ? `s${i}` : `a${i}`)).join('\n')
  const b = Array.from({ length: DIFF_LIMIT }, (_, i) => (shared(i) ? `s${i}` : `b${i}`)).join('\n')
  const d = lineDiff(a, b)
  expect(d).toHaveLength(2 * DIFF_LIMIT)
  expect(d.slice(0, DIFF_LIMIT).every((l) => l.op === '-')).toBe(true)
  expect(d.slice(DIFF_LIMIT).every((l) => l.op === '+')).toBe(true)
})

test('a large file with one change still gets an exact diff (common prefix/suffix)', () => {
  const base = Array.from({ length: 3000 }, (_, i) => `l${i}`)
  const changed = base.slice()
  changed[1500] = 'x'
  const d = lineDiff(base.join('\n'), changed.join('\n'))
  expect(d.filter((l) => l.op !== ' ').map((l) => l.op + l.text)).toEqual(['-l1500', '+x'])
  expect(d).toHaveLength(3001)
})

test('just below the limit an exact diff is computed', () => {
  const a = Array.from({ length: 50 }, (_, i) => (i % 2 ? `s${i}` : `a${i}`)).join('\n')
  const b = Array.from({ length: 50 }, (_, i) => (i % 2 ? `s${i}` : `b${i}`)).join('\n')
  expect(lineDiff(a, b).filter((l) => l.op === ' ')).toHaveLength(25)
})

test('lineEndingOnly: CRLF/LF and final newline only', () => {
  expect(lineEndingOnly('a\r\nb\r\n', 'a\nb\n')).toBe(true)
  expect(lineEndingOnly('a\n', 'a')).toBe(true)
  expect(lineEndingOnly('a\n', 'b\n')).toBe(false)
  expect(lineEndingOnly('a', 'a')).toBe(false)
})
