import { beforeEach, expect, test, vi } from 'vitest'
// The worker is a classic script without a build step: load its source as text and
// evaluate it with fake service-worker globals.
import swSource from '../../public/sw.js?raw'

type Strategy = 'bypass' | 'cache-first' | 'network-first'
type Listener = (e: unknown) => void

const ORIGIN = 'https://dash.example'

interface FakeRes {
  status: number
  type: string
  statusText: string
  headers: Headers
  body: string | null
  clone(): FakeRes
}

function res(status = 200, type = 'basic', body = 'x', headers: Record<string, string> = {}): FakeRes {
  const r: FakeRes = {
    status,
    type,
    statusText: '',
    headers: new Headers(headers),
    body,
    clone: () => r,
  }
  return r
}

class FakeCaches {
  store = new Map<string, Map<string, FakeRes>>()
  async open(name: string) {
    let c = this.store.get(name)
    if (!c) this.store.set(name, (c = new Map()))
    return {
      match: async (k: string) => c.get(k),
      put: async (k: string, v: FakeRes) => void c.set(k, v),
    }
  }
  async keys() {
    return [...this.store.keys()]
  }
  async delete(name: string) {
    return this.store.delete(name)
  }
}

function load() {
  const listeners = new Map<string, Listener>()
  const self = {
    location: { origin: ORIGIN },
    addEventListener: (t: string, fn: Listener) => listeners.set(t, fn),
    skipWaiting: vi.fn(async () => {}),
    clients: { claim: vi.fn(async () => {}) },
  }
  const caches = new FakeCaches()
  const fetchFn = vi.fn()
  const swStrategy = new Function('self', 'caches', 'fetch', `${swSource}\nreturn swStrategy`)(
    self,
    caches,
    fetchFn,
  ) as (url: URL, method: string) => Strategy
  return { swStrategy, listeners, self, caches, fetchFn }
}

let sw: ReturnType<typeof load>
beforeEach(() => {
  sw = load()
})

const cases: [string, string, Strategy][] = [
  ['GET', '/api/auth/me', 'bypass'],
  ['GET', '/api/auth/login', 'bypass'],
  ['GET', '/api/editor/schema', 'bypass'],
  ['GET', '/api/stream', 'bypass'],
  ['GET', '/api/kiosk/wand', 'bypass'],
  ['POST', '/api/dashboard', 'bypass'],
  ['PUT', '/assets/x.js', 'bypass'],
  ['GET', 'https://evil.example/assets/x.js', 'bypass'],
  ['GET', '/api/unknown', 'bypass'],
  ['GET', '/assets/index-abc123.js', 'cache-first'],
  ['GET', '/icons/apple-touch-icon.png', 'cache-first'],
  ['GET', '/icon.svg', 'cache-first'],
  ['GET', '/api/icons/jellyfin', 'network-first'],
  ['PUT', '/api/icons/jellyfin', 'bypass'],
  ['GET', '/manifest.webmanifest', 'cache-first'],
  ['GET', '/', 'network-first'],
  ['GET', '/kiosk/wand', 'network-first'],
  ['GET', '/some/deep/path', 'network-first'],
  ['GET', '/api/dashboard', 'network-first'],
  ['GET', '/api/state', 'network-first'],
  ['GET', '/api/theme.css?name=daylight&v=3', 'network-first'],
  ['GET', '/api/custom.css?v=1', 'network-first'],
  ['GET', '/api/tiles/cpu%2F1/range?range=6h', 'network-first'],
]

test.each(cases)('swStrategy %s %s → %s', (method, path, want) => {
  expect(sw.swStrategy(new URL(path, ORIGIN), method)).toBe(want)
})

function fetchEvent(path: string, mode: RequestMode = 'same-origin', method = 'GET') {
  const waits: Promise<unknown>[] = []
  let responded: Promise<FakeRes> | null = null
  const e = {
    request: { url: new URL(path, ORIGIN).href, method, mode },
    respondWith: (p: Promise<FakeRes>) => (responded = p),
    waitUntil: (p: Promise<unknown>) => waits.push(p),
  }
  sw.listeners.get('fetch')!(e)
  return {
    get responded() {
      return responded
    },
    settle: async () => {
      const r = await responded
      await Promise.all(waits)
      return r
    },
  }
}

const cached = async (key: string) => sw.caches.store.get('ezdash-v1')?.get(key)

test('bypass requests are left to the browser', () => {
  expect(fetchEvent('/api/stream').responded).toBeNull()
  expect(fetchEvent('/api/dashboard', 'same-origin', 'POST').responded).toBeNull()
})

test('network-first stores only 200 basic responses', async () => {
  sw.fetchFn.mockResolvedValueOnce(res(500))
  await fetchEvent('/api/dashboard').settle()
  expect(await cached('/api/dashboard')).toBeUndefined()
  sw.fetchFn.mockResolvedValueOnce(res(200, 'opaqueredirect'))
  await fetchEvent('/api/dashboard').settle()
  expect(await cached('/api/dashboard')).toBeUndefined()
  sw.fetchFn.mockResolvedValueOnce(res(200, 'basic', 'dash'))
  const r = await fetchEvent('/api/dashboard').settle()
  expect(r?.body).toBe('dash')
  expect((await cached('/api/dashboard'))?.body).toBe('dash')
})

test('network failure serves the cache with X-Ezdash-Offline: 1', async () => {
  sw.fetchFn.mockResolvedValueOnce(res(200, 'basic', 'state', { 'Content-Type': 'application/json' }))
  await fetchEvent('/api/state').settle()
  sw.fetchFn.mockRejectedValueOnce(new TypeError('Failed to fetch'))
  const r = (await fetchEvent('/api/state').settle()) as unknown as Response
  expect(r.headers.get('X-Ezdash-Offline')).toBe('1')
  expect(r.headers.get('Content-Type')).toBe('application/json')
  expect(await r.text()).toBe('state')
})

test('network failure without a cached copy rejects', async () => {
  sw.fetchFn.mockRejectedValueOnce(new TypeError('Failed to fetch'))
  await expect(fetchEvent('/api/state').settle()).rejects.toThrow(TypeError)
})

test('theme and custom CSS match the cache regardless of the v query', async () => {
  sw.fetchFn.mockResolvedValueOnce(res(200, 'basic', 'theme'))
  await fetchEvent('/api/theme.css?name=daylight&v=1').settle()
  sw.fetchFn.mockResolvedValueOnce(res(200, 'basic', 'custom'))
  await fetchEvent('/api/custom.css?v=1').settle()
  sw.fetchFn.mockRejectedValue(new TypeError('offline'))
  const t = (await fetchEvent('/api/theme.css?name=daylight&v=9').settle()) as unknown as Response
  expect(await t.text()).toBe('theme')
  const c = (await fetchEvent('/api/custom.css?v=9').settle()) as unknown as Response
  expect(await c.text()).toBe('custom')
  // the theme name still matters
  await expect(fetchEvent('/api/theme.css?name=graphite&v=9').settle()).rejects.toThrow()
})

test('offline navigation falls back to the cached app shell', async () => {
  sw.fetchFn.mockResolvedValueOnce(res(200, 'basic', 'shell', { 'Content-Type': 'text/html; charset=utf-8' }))
  await fetchEvent('/', 'navigate').settle()
  sw.fetchFn.mockRejectedValueOnce(new TypeError('offline'))
  const r = (await fetchEvent('/kiosk/wand', 'navigate').settle()) as unknown as Response
  expect(await r.text()).toBe('shell')
})

test('cache-first answers from the cache without the network', async () => {
  sw.fetchFn.mockResolvedValueOnce(res(200, 'basic', 'js'))
  await fetchEvent('/assets/a.js').settle()
  const r = await fetchEvent('/assets/a.js').settle()
  expect(r?.body).toBe('js')
  expect(sw.fetchFn).toHaveBeenCalledTimes(1)
})

test('a fetch started before a clear does not refill the cache', async () => {
  let resolve!: (r: FakeRes) => void
  sw.fetchFn.mockReturnValueOnce(new Promise<FakeRes>((r) => (resolve = r)))
  const pending = fetchEvent('/api/dashboard')
  const waits: Promise<unknown>[] = []
  sw.listeners.get('message')!({ data: { type: 'clear' }, waitUntil: (p: Promise<unknown>) => waits.push(p) })
  await Promise.all(waits)
  resolve(res(200, 'basic', 'old account'))
  await pending.settle()
  expect(await cached('/api/dashboard')).toBeUndefined()
  // later fetches cache again
  sw.fetchFn.mockResolvedValueOnce(res(200, 'basic', 'dash'))
  await fetchEvent('/api/dashboard').settle()
  expect((await cached('/api/dashboard'))?.body).toBe('dash')
})

test('cache-first never stores an HTML answer (SPA fallback for a missing asset)', async () => {
  sw.fetchFn.mockResolvedValueOnce(res(200, 'basic', '<!doctype html>', { 'Content-Type': 'text/html; charset=utf-8' }))
  await fetchEvent('/assets/gone.js').settle()
  expect(await cached('/assets/gone.js')).toBeUndefined()
})

test('install precaches the shell and its same-origin /assets/ references, best effort', async () => {
  const html =
    '<link rel="stylesheet" href="/assets/index-a.css"><script type="module" src="/assets/index-b.js"></script>' +
    '<script src="https://cdn.example/assets/x.js"></script><link rel="icon" href="/icon.svg">'
  sw.fetchFn.mockImplementation(async (u: string) => {
    if (u === '/') return { ...res(200, 'basic', html, { 'Content-Type': 'text/html' }), text: async () => html, clone() { return this } }
    if (u === '/assets/index-a.css') return res(200, 'basic', 'css', { 'Content-Type': 'text/css' })
    throw new TypeError('flaky')
  })
  const waits: Promise<unknown>[] = []
  sw.listeners.get('install')!({ waitUntil: (p: Promise<unknown>) => waits.push(p) })
  await Promise.all(waits)
  expect((await cached('/'))?.body).toBe(html)
  expect((await cached('/assets/index-a.css'))?.body).toBe('css')
  expect(await cached('/assets/index-b.js')).toBeUndefined() // failed fetch: install still succeeds
  expect(sw.fetchFn.mock.calls.map((c) => c[0])).toEqual(['/', '/assets/index-a.css', '/assets/index-b.js'])
})

test('install stores /, activate drops other ezdash caches and claims clients', async () => {
  sw.fetchFn.mockResolvedValueOnce({ ...res(200, 'basic', 'shell'), text: async () => 'shell', clone() { return this } })
  const waits: Promise<unknown>[] = []
  const ev = { waitUntil: (p: Promise<unknown>) => waits.push(p) }
  sw.listeners.get('install')!(ev)
  await Promise.all(waits)
  expect((await cached('/'))?.body).toBe('shell')

  await sw.caches.open('ezdash-v0')
  await sw.caches.open('other')
  sw.listeners.get('activate')!(ev)
  await Promise.all(waits)
  expect(await sw.caches.keys()).toEqual(['ezdash-v1', 'other'])
  expect(sw.self.clients.claim).toHaveBeenCalled()
})

test('message clear deletes all ezdash caches', async () => {
  await sw.caches.open('ezdash-v1')
  await sw.caches.open('ezdash-v0')
  await sw.caches.open('other')
  const waits: Promise<unknown>[] = []
  sw.listeners.get('message')!({ data: { type: 'clear' }, waitUntil: (p: Promise<unknown>) => waits.push(p) })
  await Promise.all(waits)
  expect(await sw.caches.keys()).toEqual(['other'])
})
