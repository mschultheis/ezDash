import { afterEach, expect, test, vi } from 'vitest'
import {
  ConflictError,
  ValidationError,
  NEW_TILE_ID,
  canOpenTile,
  contentOfVersion,
  isSourceName,
  deleteSource,
  deleteTile,
  fileOfError,
  dropPos,
  getTile,
  moveTile,
  parseSize,
  previewDashboard,
  putFile,
  putTile,
  restoreHistory,
  snapSize,
  tileForSave,
} from './editor'
import { ApiError } from './auth'
import type { Dashboard, TileDef } from './types'

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

test('409 conflict becomes ConflictError with content and version', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json(409, { error: 'conflict', content: 'pages: []\n', version: 'abcd' })))
  const err = await putTile('t1', { widget: 'stat' }, 'old').catch((e) => e)
  expect(err).toBeInstanceOf(ConflictError)
  expect(err.content).toBe('pages: []\n')
  expect(err.version).toBe('abcd')
  expect(err.file).toBe('dashboard.yaml')
  expect(err.baseVersion).toBe('old')
})

test('ConflictError names the file of source, raw file and restore writes', async () => {
  vi.stubGlobal('fetch', vi.fn().mockImplementation(async () => json(409, { error: 'conflict', content: '', version: 'n' })))
  const a = await deleteSource('s', 'v1').catch((e) => e)
  expect([a.file, a.baseVersion]).toEqual(['sources.yaml', 'v1'])
  const b = await putFile('ezdash.yaml', 'x', 'v2').catch((e) => e)
  expect([b.file, b.baseVersion]).toEqual(['ezdash.yaml', 'v2'])
  const c = await restoreHistory('dashboard.yaml', 'id', 'v3').catch((e) => e)
  expect([c.file, c.baseVersion]).toEqual(['dashboard.yaml', 'v3'])
})

test('contentOfVersion finds a version in the history', async () => {
  const f = vi
    .fn()
    .mockResolvedValueOnce(json(200, { entries: [{ id: 'i2', time: '', version: 'v2', size: 1 }, { id: 'i1', time: '', version: 'v1', size: 1 }] }))
    .mockResolvedValueOnce(json(200, { content: 'old\n', version: 'cur' }))
    .mockResolvedValueOnce(json(200, { entries: [] }))
  vi.stubGlobal('fetch', f)
  expect(await contentOfVersion('sources.yaml', 'v1')).toBe('old\n')
  expect(f.mock.calls[1][0]).toBe('/api/editor/history/sources.yaml/i1')
  expect(await contentOfVersion('sources.yaml', 'v9')).toBeNull()
})

test('isSourceName mirrors the server pattern', () => {
  expect(isSourceName('prom-1_a')).toBe(true)
  expect(isSourceName('')).toBe(false)
  expect(isSourceName('-x')).toBe(false)
  expect(isSourceName('Prom')).toBe(false)
  expect(isSourceName('a'.repeat(64))).toBe(false)
})

test('fileOfError picks the file a config error names', () => {
  expect(fileOfError('sources.yaml: line 3: bad')).toBe('sources.yaml')
  expect(fileOfError('/config/ezdash.yaml: auth: x')).toBe('ezdash.yaml')
  expect(fileOfError('something else')).toBe('dashboard.yaml')
  expect(fileOfError(null)).toBe('dashboard.yaml')
})

test('409 source exists stays an ApiError', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json(409, { error: 'source exists' })))
  const err = await moveTile('t1', { page: 0, group: 0, index: 0 }, 'v').catch((e) => e)
  expect(err).not.toBeInstanceOf(ConflictError)
  expect(err).toBeInstanceOf(ApiError)
})

test('422 becomes ValidationError with message', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json(422, { error: 'size: bad' })))
  const err = await putTile('t1', {}, 'v').catch((e) => e)
  expect(err).toBeInstanceOf(ValidationError)
  expect(err.message).toBe('size: bad')
})

test('request shapes', async () => {
  const f = vi
    .fn()
    .mockResolvedValueOnce(json(200, { tile: { title: 'x' }, pos: { page: 0, group: 1, index: 2 }, version: 'v1' }))
    .mockResolvedValueOnce(json(200, { version: 'v2' }))
    .mockResolvedValueOnce(json(200, { version: 'v3' }))
  vi.stubGlobal('fetch', f)
  const doc = await getTile('a b')
  expect(doc.pos.group).toBe(1)
  expect(f.mock.calls[0][0]).toBe('/api/editor/tiles/a%20b')
  expect(await moveTile('x', { page: 0, group: 0, index: 1 }, 'v1')).toEqual({ version: 'v2' })
  expect(f.mock.calls[1][0]).toBe('/api/editor/tiles/x/move')
  expect(JSON.parse(f.mock.calls[1][1].body)).toEqual({ pos: { page: 0, group: 0, index: 1 }, version: 'v1' })
  await deleteTile('x', 'v 2')
  expect(f.mock.calls[2][0]).toBe('/api/editor/tiles/x?version=v%202')
  expect(f.mock.calls[2][1].method).toBe('DELETE')
})

test('parseSize mirrors config.ParseSize', () => {
  expect(parseSize('s')).toEqual({ w: 2, h: 1 })
  expect(parseSize('m')).toEqual({ w: 2, h: 2 })
  expect(parseSize('l')).toEqual({ w: 4, h: 2 })
  expect(parseSize('xl')).toEqual({ w: 8, h: 2 })
  expect(parseSize('3x1')).toEqual({ w: 3, h: 1 })
  expect(parseSize('')).toEqual({ w: 2, h: 2 })
  expect(parseSize(undefined)).toEqual({ w: 2, h: 2 })
  expect(parseSize('9x9')).toBeNull()
})

test('dropPos: index relative to the list after removal', () => {
  const from = { page: 0, group: 0, index: 1 }
  // before tile 3 in same group → index 2 after removal
  expect(dropPos(from, 0, 3, false)).toEqual({ page: 0, group: 0, index: 2 })
  // after tile 3 → index 3
  expect(dropPos(from, 0, 3, true)).toEqual({ page: 0, group: 0, index: 3 })
  // before tile 0 → 0
  expect(dropPos(from, 0, 0, false)).toEqual({ page: 0, group: 0, index: 0 })
  // onto itself or right after the previous one: no move
  expect(dropPos(from, 0, 1, false)).toBeNull()
  expect(dropPos(from, 0, 1, true)).toBeNull()
  expect(dropPos(from, 0, 0, true)).toBeNull()
  expect(dropPos(from, 0, 2, false)).toBeNull()
  // other group: no shift
  expect(dropPos(from, 1, 0, false)).toEqual({ page: 0, group: 1, index: 0 })
  expect(dropPos(from, 1, 4, true)).toEqual({ page: 0, group: 1, index: 5 })
})

test('snapSize snaps to columns and rows and clamps', () => {
  const m = { colW: 100, rowH: 74, gap: 8, mobile: false }
  expect(snapSize(2, 2, 0, 0, m)).toEqual({ w: 2, h: 2 })
  expect(snapSize(2, 2, 110, 85, m)).toEqual({ w: 3, h: 3 })
  expect(snapSize(2, 2, 40, 30, m)).toEqual({ w: 2, h: 2 })
  expect(snapSize(2, 2, 60, 50, m)).toEqual({ w: 3, h: 3 })
  expect(snapSize(2, 2, 5000, 5000, m)).toEqual({ w: 8, h: 6 })
  expect(snapSize(2, 2, -5000, -5000, m)).toEqual({ w: 1, h: 1 })
  // mobile: only the height changes
  expect(snapSize(2, 2, 500, 85, { ...m, mobile: true })).toEqual({ w: 2, h: 3 })
})

const tdef = (id: string, extra: Partial<TileDef> = {}): TileDef => ({
  id,
  title: id,
  icon: '',
  href: '',
  widget: 'stat',
  w: 2,
  h: 2,
  sparkline: false,
  range: 0,
  series: [],
  values: [],
  mobile: null,
  keywords: [],
  ...extra,
})

const dash = (): Dashboard => ({
  title: 'd',
  theme: '',
  noAuth: false,
  noAuthAcknowledged: false,
  configError: null,
  themeError: null,
  pages: [{ name: 'p', groups: [{ name: 'g', showTitle: false, tiles: [tdef('a'), tdef('b')] }] }],
  kiosks: {},
  search: { url: '' },
})

test('previewDashboard applies title, icon, size and widget to a copy', () => {
  const d = dash()
  const p = previewDashboard(d, 'b', { title: 'B!', icon: 'mdi:x', size: '4x1', widget: 'timeseries' })
  expect(p.pages[0].groups[0].tiles[1]).toMatchObject({ title: 'B!', icon: 'mdi:x', w: 4, h: 1, widget: 'timeseries' })
  expect(d.pages[0].groups[0].tiles[1].title).toBe('b')
})

test('previewDashboard keeps the old size on an invalid size and the widget of template tiles', () => {
  const p = previewDashboard(dash(), 'a', { size: '9x9', template: 'node', widget: 'list' })
  expect(p.pages[0].groups[0].tiles[0]).toMatchObject({ w: 2, h: 2, widget: 'stat' })
})

test('previewDashboard keeps base values for keys absent from the draft', () => {
  const p = previewDashboard(dash(), 'a', { size: '1x1' })
  expect(p.pages[0].groups[0].tiles[0]).toMatchObject({ title: 'a', w: 1, h: 1, widget: 'stat' })
})

test('previewDashboard appends a new tile at the given position', () => {
  const p = previewDashboard(dash(), null, { title: 'neu', widget: 'link' }, { page: 0, group: 0, index: -1 })
  const ts = p.pages[0].groups[0].tiles
  expect(ts).toHaveLength(3)
  expect(ts[2]).toMatchObject({ title: 'neu', widget: 'link' })
})

test('tileForSave cleans and drops fields of the other tile kind', () => {
  expect(tileForSave({ widget: 'stat', params: { a: 'b' }, title: '', values: [] })).toEqual({ widget: 'stat' })
  expect(tileForSave({ template: 'node', params: { host: 'x' }, widget: 'stat', values: [{ source: 'a' }], sparkline: true })).toEqual({
    template: 'node',
    params: { host: 'x' },
  })
})

test('canOpenTile: never while an editor is open, never the new-tile preview', () => {
  expect(canOpenTile('a', false)).toBe(true)
  expect(canOpenTile('a', true)).toBe(false)
  expect(canOpenTile(NEW_TILE_ID, false)).toBe(false)
  expect(canOpenTile(NEW_TILE_ID, true)).toBe(false)
})

test('testTile posts the tile and rejects with the server message on 400', async () => {
  const f = vi
    .fn()
    .mockResolvedValueOnce(json(200, { steps: [{ kind: 'request', duration_ms: 3 }] }))
    .mockResolvedValueOnce(json(400, { error: 'param url: required' }))
  vi.stubGlobal('fetch', f)
  const { testTile } = await import('./editor')
  expect((await testTile({ template: 'x' })).steps).toHaveLength(1)
  expect(JSON.parse(f.mock.calls[0][1].body)).toEqual({ tile: { template: 'x' } })
  const err = await testTile({ template: 'x' }).catch((e) => e)
  expect(err).toBeInstanceOf(ApiError)
  expect(err.message).toBe('param url: required')
})

test('testTile 429 carries Retry-After', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ error: 'too many tests' }), {
        status: 429,
        headers: { 'Content-Type': 'application/json', 'Retry-After': '42' },
      }),
    ),
  )
  const { testTile } = await import('./editor')
  const err = await testTile({ template: 'x' }).catch((e) => e)
  expect(err).toBeInstanceOf(ApiError)
  expect(err.retryAfter).toBe(42)
})
