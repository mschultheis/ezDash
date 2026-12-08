import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { resetReloadGuard } from './auth'
import { connect } from './stream'
import type { TileState } from './types'

class FakeES {
  static instances: FakeES[] = []
  onopen: (() => void) | null = null
  onerror: (() => void) | null = null
  closed = false
  listeners = new Map<string, ((e: MessageEvent) => void)[]>()
  constructor(public url: string) {
    FakeES.instances.push(this)
  }
  addEventListener(t: string, fn: (e: MessageEvent) => void) {
    this.listeners.set(t, [...(this.listeners.get(t) ?? []), fn])
  }
  close() {
    this.closed = true
  }
  emit(t: string, data: string) {
    for (const fn of this.listeners.get(t) ?? []) fn({ data } as MessageEvent)
  }
}

class FakeDoc extends EventTarget {
  visibilityState: DocumentVisibilityState = 'hidden'
}

const tile = (id: string): TileState => ({ id, status: 'ok', updated: 1, stale: false, values: [] })

function setup() {
  const doc = new FakeDoc()
  const win = new EventTarget()
  const opts = { onState: vi.fn(), onConfig: vi.fn(), onStatus: vi.fn(), onResume: vi.fn() }
  const dispose = connect(opts, {
    EventSource: FakeES as unknown as typeof EventSource,
    doc: doc as unknown as Document,
    win: win as unknown as Window,
  })
  return { doc, win, opts, dispose }
}

const pageshow = (persisted: boolean) => Object.assign(new Event('pageshow'), { persisted })

beforeEach(() => {
  resetReloadGuard()
  FakeES.instances = []
  vi.useFakeTimers()
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

test('opens /api/stream and dispatches state/config, live on open', () => {
  const { opts } = setup()
  const es = FakeES.instances[0]
  expect(es.url).toBe('/api/stream')
  es.onopen?.()
  expect(opts.onStatus).toHaveBeenLastCalledWith('live')
  es.emit('state', JSON.stringify(tile('a')))
  expect(opts.onState).toHaveBeenCalledWith(tile('a'))
  es.emit('config', '{}')
  expect(opts.onConfig).toHaveBeenCalledTimes(1)
})

test('live after first state message even without open', () => {
  const { opts } = setup()
  FakeES.instances[0].emit('state', JSON.stringify(tile('a')))
  expect(opts.onStatus).toHaveBeenLastCalledWith('live')
})

test('ignores malformed state data', () => {
  const { opts } = setup()
  FakeES.instances[0].emit('state', 'not json')
  expect(opts.onState).not.toHaveBeenCalled()
})

test('reconnects with backoff 1s, 2s, 4s and resets after open', () => {
  const { opts } = setup()
  FakeES.instances[0].onerror?.()
  expect(opts.onStatus).toHaveBeenLastCalledWith('reconnecting')
  expect(FakeES.instances[0].closed).toBe(true)
  vi.advanceTimersByTime(999)
  expect(FakeES.instances).toHaveLength(1)
  vi.advanceTimersByTime(1)
  expect(FakeES.instances).toHaveLength(2)

  FakeES.instances[1].onerror?.()
  vi.advanceTimersByTime(1999)
  expect(FakeES.instances).toHaveLength(2)
  vi.advanceTimersByTime(1)
  expect(FakeES.instances).toHaveLength(3)

  FakeES.instances[2].onerror?.()
  vi.advanceTimersByTime(3999)
  expect(FakeES.instances).toHaveLength(3)
  vi.advanceTimersByTime(1)
  expect(FakeES.instances).toHaveLength(4)

  // successful open resets the backoff
  FakeES.instances[3].onopen?.()
  expect(opts.onStatus).toHaveBeenLastCalledWith('live')
  FakeES.instances[3].onerror?.()
  vi.advanceTimersByTime(1000)
  expect(FakeES.instances).toHaveLength(5)
})

test('backoff caps at 30s', () => {
  setup()
  let delay = 1000
  for (let i = 0; i < 8; i++) {
    const es = FakeES.instances[FakeES.instances.length - 1]
    es.onerror?.()
    const expected = Math.min(delay, 30000)
    vi.advanceTimersByTime(expected - 1)
    const n = FakeES.instances.length
    vi.advanceTimersByTime(1)
    expect(FakeES.instances.length).toBe(n + 1)
    delay *= 2
  }
  expect(Math.min(delay, 30000)).toBe(30000)
})

test('refetches on visible: new EventSource and GET /api/state', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    json: async () => [tile('a'), tile('b')],
  })
  vi.stubGlobal('fetch', fetchMock)
  const { doc, opts } = setup()
  doc.visibilityState = 'visible'
  doc.dispatchEvent(new Event('visibilitychange'))
  expect(FakeES.instances).toHaveLength(2)
  expect(FakeES.instances[0].closed).toBe(true)
  expect(fetchMock).toHaveBeenCalledTimes(1)
  expect(fetchMock.mock.calls[0][0]).toBe('/api/state')
  await vi.advanceTimersByTimeAsync(0)
  expect(opts.onState).toHaveBeenCalledTimes(2)
})

test('hidden visibilitychange does nothing', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
  const { doc } = setup()
  doc.visibilityState = 'hidden'
  doc.dispatchEvent(new Event('visibilitychange'))
  expect(FakeES.instances).toHaveLength(1)
  expect(fetchMock).not.toHaveBeenCalled()
})

test('visible cancels a pending reconnect timer', () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => [] }))
  const { doc } = setup()
  FakeES.instances[0].onerror?.()
  doc.visibilityState = 'visible'
  doc.dispatchEvent(new Event('visibilitychange'))
  expect(FakeES.instances).toHaveLength(2)
  vi.advanceTimersByTime(60000)
  expect(FakeES.instances).toHaveLength(2)
})

test('disposer closes stream, clears timer and removes listener', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
  const { doc, dispose } = setup()
  FakeES.instances[0].onerror?.()
  dispose()
  vi.advanceTimersByTime(60000)
  expect(FakeES.instances).toHaveLength(1)
  doc.visibilityState = 'visible'
  doc.dispatchEvent(new Event('visibilitychange'))
  expect(FakeES.instances).toHaveLength(1)
  // only the auth probe made at error time; no state refetch after dispose
  expect(fetchMock.mock.calls.map((c) => c[0])).toEqual(['/api/auth/me'])
})

test('disposer closes an open stream', () => {
  const { dispose } = setup()
  dispose()
  expect(FakeES.instances[0].closed).toBe(true)
})

test('stream error probes /api/auth/me and reloads on opaqueredirect', async () => {
  const reload = vi.fn()
  vi.stubGlobal('location', { reload })
  const f = vi.fn().mockResolvedValue({ type: 'opaqueredirect', status: 0, ok: false })
  vi.stubGlobal('fetch', f)
  setup()
  FakeES.instances[0].onerror?.()
  await vi.advanceTimersByTimeAsync(0)
  expect(f.mock.calls[0][0]).toBe('/api/auth/me')
  expect(f.mock.calls[0][1].redirect).toBe('manual')
  expect(reload).toHaveBeenCalled()
})

test('stream error with thrown fetch or 5xx does not reload', async () => {
  const reload = vi.fn()
  vi.stubGlobal('location', { reload })
  const f = vi
    .fn()
    .mockRejectedValueOnce(new Error('down'))
    .mockResolvedValueOnce({ type: 'basic', status: 502, ok: false })
  vi.stubGlobal('fetch', f)
  setup()
  FakeES.instances[0].onerror?.()
  await vi.advanceTimersByTimeAsync(0)
  await vi.advanceTimersByTimeAsync(1000)
  FakeES.instances[1].onerror?.()
  await vi.advanceTimersByTimeAsync(0)
  expect(f).toHaveBeenCalledTimes(2)
  expect(reload).not.toHaveBeenCalled()
})

test('pageshow from the back/forward cache reconnects at once and calls onResume once', () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => [] }))
  const { win, opts } = setup()
  FakeES.instances[0].onerror?.()
  win.dispatchEvent(pageshow(true))
  expect(FakeES.instances).toHaveLength(2)
  expect(FakeES.instances[0].closed).toBe(true)
  expect(opts.onResume).toHaveBeenCalledTimes(1)
  vi.advanceTimersByTime(60000) // the pending backoff timer is gone
  expect(FakeES.instances).toHaveLength(2)
})

test('pageshow without persisted (first load) does nothing', () => {
  const { win, opts } = setup()
  win.dispatchEvent(pageshow(false))
  expect(FakeES.instances).toHaveLength(1)
  expect(opts.onResume).not.toHaveBeenCalled()
})

test('online reconnects at once and calls onResume once', () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => [] }))
  const { win, opts } = setup()
  win.dispatchEvent(new Event('online'))
  expect(FakeES.instances).toHaveLength(2)
  expect(opts.onResume).toHaveBeenCalledTimes(1)
})

test('visible calls onResume after reconnecting', () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => [] }))
  const { doc, opts } = setup()
  opts.onResume.mockImplementation(() => expect(FakeES.instances).toHaveLength(2))
  doc.visibilityState = 'visible'
  doc.dispatchEvent(new Event('visibilitychange'))
  expect(opts.onResume).toHaveBeenCalledTimes(1)
})

test('disposer removes the pageshow and online listeners', () => {
  const { win, opts, dispose } = setup()
  dispose()
  win.dispatchEvent(pageshow(true))
  win.dispatchEvent(new Event('online'))
  expect(FakeES.instances).toHaveLength(1)
  expect(opts.onResume).not.toHaveBeenCalled()
})
