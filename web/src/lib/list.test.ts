import { expect, test } from 'vitest'
import { listRows, visibleRows } from './list'
import type { RangeResult, TileDef, TileState } from './types'

const tile = {
  id: 't',
  title: 'T',
  icon: '',
  href: '',
  widget: 'list',
  w: 3,
  h: 2,
  sparkline: true,
  range: 0,
  series: [],
  values: [{ label: 'cfg', unit: '%' }],
  mobile: null,
  keywords: [],
} satisfies TileDef

const state = (values: TileState['values']): TileState => ({
  id: 't',
  status: 'ok',
  updated: 1,
  stale: false,
  values,
})

test('rows from state with text and status', () => {
  const rows = listRows(tile, state([{ label: 'nas', value: null, text: 'ok', unit: '', status: 'ok' }]), null)
  expect(rows).toHaveLength(1)
  expect(rows[0]).toMatchObject({ label: 'nas', value: null, text: 'ok', status: 'ok', spark: null })
})

test('placeholder rows without state', () => {
  const rows = listRows(tile, undefined, null)
  expect(rows).toEqual([{ label: 'cfg', value: null, unit: '%', status: 'unknown', spark: null }])
})

const range: RangeResult = {
  labels: ['CPU b', 'CPU a'],
  units: ['%', '%'],
  data: [
    [1, 2],
    [10, 11],
    [20, 21],
  ],
}

test('spark column matched by label', () => {
  const rows = listRows(tile, state([{ label: 'CPU a', value: 21, unit: '%', status: 'ok' }]), range)
  expect(rows[0].spark).toEqual([[1, 2], [20, 21]])
})

test('no spark for unknown label', () => {
  const rows = listRows(tile, state([{ label: 'other', value: 1, unit: '%', status: 'ok' }]), range)
  expect(rows[0].spark).toBeNull()
})

test('visibleRows', () => {
  expect(visibleRows(2, 3)).toEqual({ shown: 3, hidden: 0 })
  expect(visibleRows(2, 12)).toEqual({ shown: 4, hidden: 8 })
})

test('duplicate labels keep one row each', () => {
  const v = { label: 'a', value: 1, unit: '%', status: 'ok' as const }
  expect(listRows(tile, state([v, v]), null)).toHaveLength(2)
})
