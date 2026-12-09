import { expect, test } from 'vitest'
import {
  ErrorWatch,
  addressWithoutHash,
  kioskRows,
  kioskSession,
  kioskTiles,
  longPressReady,
  meRetryDelay,
  newErrors,
  paginate,
  pressKind,
  profileFromPath,
  screenOf,
  singleFlight,
  tokenAction,
  tokenFromHash,
} from './kiosk'
import type { Dashboard, Kiosk, TileDef, TileState } from './types'

function tile(id: string, w = 2, h = 1, p: Partial<TileDef> = {}): TileDef {
  return {
    id, title: id, icon: '', href: '', widget: 'stat', w, h, sparkline: false, range: 0,
    series: [], values: [], mobile: null, keywords: [], ...p,
  }
}

const many = (n: number, w = 2, h = 1) => Array.from({ length: n }, (_, i) => tile(`t${i}`, w, h))

test('kioskRows: profile rows win, else derived from the height and clamped', () => {
  expect(kioskRows(400, 28, 0)).toBe(4)
  expect(kioskRows(800, 28, 0)).toBe(8)
  expect(kioskRows(400, 28, 3)).toBe(3)
  expect(kioskRows(100, 28, 0)).toBe(2)
  expect(kioskRows(5000, 28, 0)).toBe(12)
})

test('paginate: twelve 2x1 tiles fit one 8x4 screen', () => {
  const s = paginate(many(12), 8, 4)
  expect(s).toHaveLength(1)
  expect(s[0]).toHaveLength(12)
  expect(s[0][0]).toMatchObject({ col: 1, row: 1, w: 2, h: 1 })
  expect(s[0][4]).toMatchObject({ col: 1, row: 2 })
})

test('paginate: seventeen 2x1 tiles need two screens', () => {
  const s = paginate(many(17), 8, 4)
  expect(s.map((x) => x.length)).toEqual([16, 1])
  expect(s[1][0]).toMatchObject({ col: 1, row: 1 })
})

test('paginate: oversized tiles are clamped to the screen', () => {
  const s = paginate([tile('big', 8, 6), tile('wide', 12, 1)], 8, 4)
  expect(s[0][0]).toMatchObject({ w: 8, h: 4, col: 1, row: 1 })
  expect(s[1][0]).toMatchObject({ w: 8, h: 1 })
})

test('paginate: order stays stable, earlier screens are not backfilled', () => {
  const s = paginate([tile('a', 4, 4), tile('b', 4, 4), tile('c', 2, 1)], 8, 4)
  expect(s.map((x) => x.map((p) => p.tile.id))).toEqual([['a', 'b'], ['c']])
  // a later small tile does not go back into a gap of a finished screen
  const t = paginate([tile('a', 6, 4), tile('b', 4, 1), tile('c', 2, 1)], 8, 4)
  expect(t.map((x) => x.map((p) => p.tile.id))).toEqual([['a'], ['b', 'c']])
})

test('paginate: first free spot row by row, column by column', () => {
  const s = paginate([tile('a', 2, 2), tile('b', 6, 1), tile('c', 6, 1), tile('d', 2, 1)], 8, 4)
  expect(s[0].map((p) => [p.tile.id, p.col, p.row])).toEqual([
    ['a', 1, 1],
    ['b', 3, 1],
    ['c', 3, 2],
    ['d', 1, 3],
  ])
})

test('paginate: link tiles are left out, empty input gives no screens', () => {
  const s = paginate([tile('l', 2, 1, { widget: 'link' }), tile('a')], 8, 4)
  expect(s.flat().map((p) => p.tile.id)).toEqual(['a'])
  expect(paginate([], 8, 4)).toEqual([])
  expect(paginate([tile('l', 2, 1, { widget: 'link' })], 8, 4)).toEqual([])
})

test('paginate: link tiles with a check are shown (their health is watched)', () => {
  const s = paginate([tile('l', 2, 1, { widget: 'link', check: true }), tile('a')], 8, 4)
  expect(s.flat().map((p) => p.tile.id)).toEqual(['l', 'a'])
})

test('kioskTiles: tiles of the profile pages in profile order', () => {
  const d = {
    pages: [
      { name: 'A', groups: [{ name: '', showTitle: false, tiles: [tile('a1'), tile('a2')] }] },
      { name: 'B', groups: [{ name: '', showTitle: false, tiles: [tile('b1')] }, { name: '', showTitle: false, tiles: [tile('b2')] }] },
      { name: 'C', groups: [{ name: '', showTitle: false, tiles: [tile('c1')] }] },
    ],
  } as unknown as Dashboard
  const k: Kiosk = { pages: ['B', 'A', 'missing'], interval: 20, pause: 60, detailTimeout: 30, rows: 0 }
  expect(kioskTiles(d, k).map((t) => t.id)).toEqual(['b1', 'b2', 'a1', 'a2'])
})

test('newErrors: ids that turned error', () => {
  expect(
    newErrors({ a: 'ok', b: 'error' }, [
      { id: 'a', status: 'error', updated: 0, stale: false, values: [] },
      { id: 'b', status: 'error', updated: 0, stale: false, values: [] },
    ]),
  ).toEqual(['a'])
  expect(newErrors({}, [{ id: 'x', status: 'error', updated: 0, stale: false, values: [] }])).toEqual(['x'])
})

test('screenOf finds the screen of a tile', () => {
  const s = paginate(many(17), 8, 4)
  expect(screenOf(s, 't0')).toBe(0)
  expect(screenOf(s, 't16')).toBe(1)
  expect(screenOf(s, 'nope')).toBe(-1)
})

test('tokenFromHash', () => {
  expect(tokenFromHash('#token=ezk_abc')).toBe('ezk_abc')
  expect(tokenFromHash('#x=1')).toBeNull()
  expect(tokenFromHash('')).toBeNull()
  expect(tokenFromHash('#token=abc')).toBeNull()
})

test('profileFromPath', () => {
  expect(profileFromPath('/kiosk/rack')).toBe('rack')
  expect(profileFromPath('/kiosk/rack/')).toBe('rack')
  expect(profileFromPath('/kiosk/Rack')).toBeNull()
  expect(profileFromPath('/kiosk/')).toBeNull()
  expect(profileFromPath('/')).toBeNull()
})

test('pressKind: tap, long press or neither', () => {
  expect(pressKind(200, 3)).toBe('tap')
  expect(pressKind(599, 9.9)).toBe('tap')
  expect(pressKind(600, 2)).toBe('long')
  expect(pressKind(200, 10)).toBeNull()
  expect(pressKind(900, 15)).toBeNull()
})

test('kioskSession posts the token as JSON and maps the status', async () => {
  const calls: [string, RequestInit][] = []
  const f = (status: number) =>
    (async (url: string, init: RequestInit) => {
      calls.push([url, init])
      return new Response(null, { status })
    }) as unknown as typeof fetch
  expect(await kioskSession('ezk_abc', f(204))).toBe('ok')
  expect(calls[0][0]).toBe('/api/kiosk/session')
  expect(calls[0][1].method).toBe('POST')
  expect((calls[0][1].headers as Record<string, string>)['Content-Type']).toBe('application/json')
  expect(JSON.parse(calls[0][1].body as string)).toEqual({ token: 'ezk_abc' })
  expect(await kioskSession('x', f(401))).toBe('invalid')
  expect(await kioskSession('x', f(429))).toBe('rate')
  expect(await kioskSession('x', f(500))).toBe('other')
  const down = (async () => {
    throw new TypeError('down')
  }) as unknown as typeof fetch
  expect(await kioskSession('x', down)).toBe('other')
})

test('addressWithoutHash keeps path and query, drops the hash', () => {
  expect(addressWithoutHash({ pathname: '/kiosk/rack', search: '?theme=daylight' })).toBe('/kiosk/rack?theme=daylight')
  expect(addressWithoutHash({ pathname: '/kiosk/rack', search: '' })).toBe('/kiosk/rack')
})

const st = (id: string, status: TileState['status']): TileState => ({ id, status, updated: 0, stale: false, values: [] })

test('ErrorWatch: nothing before the seed, errors present at seed time are known', () => {
  const w = new ErrorWatch()
  w.update([st('a', 'error')]) // early stream event: ignored
  expect(w.pending).toEqual([])
  w.seed([st('a', 'error'), st('b', 'ok')])
  expect(w.pending).toEqual([])
  w.update([st('a', 'error')])
  expect(w.pending).toEqual([])
  w.update([st('b', 'error')])
  expect(w.pending).toEqual(['b'])
})

test('ErrorWatch: a later seed (reload) only updates, a pending jump waits until taken', () => {
  const w = new ErrorWatch()
  w.seed([st('a', 'ok'), st('b', 'ok'), st('c', 'ok')])
  w.update([st('a', 'error')])
  w.seed([st('a', 'error'), st('b', 'error')]) // reload while paused
  expect(w.pending).toEqual(['a', 'b'])
  const screens = paginate([tile('a'), tile('b'), ...many(16)], 8, 4)
  w.update([st('a', 'ok')]) // recovered before the jump: dropped
  expect(w.take(screens)).toBe(0)
  expect(w.pending).toEqual([])
  expect(w.take(screens)).toBe(-1)
})

test('ErrorWatch.take skips tiles not on any screen', () => {
  const w = new ErrorWatch()
  w.seed([])
  w.update([st('x', 'error'), st('t16', 'error')])
  expect(w.take(paginate(many(17), 8, 4))).toBe(1)
})

test('longPressReady: the long-press timer only checks movement, never elapsed time', () => {
  expect(longPressReady(0)).toBe(true)
  expect(longPressReady(9.9)).toBe(true)
  expect(longPressReady(10)).toBe(false)
})

test('tokenAction: exchange without identity or as a kiosk, confirm for real sign-ins, wait if unknown', () => {
  expect(tokenAction('none', '')).toBe('exchange')
  expect(tokenAction('viewer', 'kiosk')).toBe('exchange') // display with an old kiosk cookie
  expect(tokenAction('editor', 'kiosk')).toBe('exchange')
  expect(tokenAction('viewer', 'proxy')).toBe('confirm')
  expect(tokenAction('editor', 'login')).toBe('confirm')
  expect(tokenAction(undefined, undefined)).toBe('wait') // /api/auth/me not answered yet
})

test('meRetryDelay: 1, 2, 4, 8 s, then every 15 s', () => {
  expect([0, 1, 2, 3, 4, 5, 20].map(meRetryDelay)).toEqual([1000, 2000, 4000, 8000, 15000, 15000, 15000])
})

test('singleFlight: overlapping calls share one run', async () => {
  let runs = 0
  let release = () => {}
  const f = singleFlight(() => {
    runs++
    return new Promise<void>((r) => (release = r))
  })
  const a = f()
  const b = f()
  expect(runs).toBe(1)
  release()
  await Promise.all([a, b])
  void f()
  expect(runs).toBe(2)
  release()
})
