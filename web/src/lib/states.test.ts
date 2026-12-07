import { expect, test } from 'vitest'
import { mergeStates } from './states'
import type { TileState } from './types'

const st = (id: string, updated: number, v = updated): TileState => ({
  id,
  status: 'ok',
  updated,
  stale: false,
  values: [{ label: 'x', value: v, unit: '', status: 'ok' }],
})

test('newer or equal fetched entries replace, older ones do not', () => {
  const cur = { a: st('a', 200), b: st('b', 100), c: st('c', 100) }
  const next = mergeStates(cur, [st('a', 150), st('b', 300), st('c', 100, 7), st('d', 50)])
  expect(next.a.updated).toBe(200) // stream was newer: kept
  expect(next.b.updated).toBe(300)
  expect(next.c.values[0].value).toBe(7) // equal updated: fetched wins
  expect(next.d.updated).toBe(50) // new tile added
})

test('does not mutate the current record', () => {
  const cur = { a: st('a', 1) }
  mergeStates(cur, [st('a', 2)])
  expect(cur.a.updated).toBe(1)
})
