import { expect, test } from 'vitest'
import { problemPage, tileCount } from './problems'
import type { Dashboard, Status, TileDef, TileState } from './types'

function tile(id: string): TileDef {
  return {
    id, title: id, icon: '', href: '', widget: 'stat', w: 2, h: 2, sparkline: false, range: 0,
    series: [], values: [], mobile: null, keywords: [],
  }
}
function st(id: string, status: Status): TileState {
  return { id, status, updated: 0, stale: false, values: [] }
}

const d = {
  pages: [
    { name: 'Home', groups: [{ name: 'A', showTitle: true, tiles: [tile('ok'), tile('w1'), tile('e1')] }] },
    { name: 'Net', groups: [{ name: 'B', showTitle: false, tiles: [tile('w2'), tile('e1')] }, { name: 'C', showTitle: true, tiles: [tile('e2')] }] },
  ],
} as unknown as Dashboard

test('errors first, grouped by page, each tile once', () => {
  const states = Object.fromEntries(
    [st('ok', 'ok'), st('w1', 'warn'), st('e1', 'error'), st('w2', 'warn'), st('e2', 'error')].map((s) => [s.id, s]),
  )
  const p = problemPage(d, states)
  expect(p.groups.map((g) => [g.name, g.showTitle, g.tiles.map((t) => t.id)])).toEqual([
    ['Home', true, ['e1', 'w1']],
    ['Net', true, ['e2', 'w2']],
  ])
  expect(tileCount(p)).toBe(4)
})

test('no problems, unknown states: empty page', () => {
  const p = problemPage(d, { ok: st('ok', 'ok'), w1: st('w1', 'unknown') })
  expect(p.groups).toEqual([])
  expect(tileCount(p)).toBe(0)
})
