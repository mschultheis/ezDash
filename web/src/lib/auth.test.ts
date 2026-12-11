import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { getDashboard } from './api'
import { needsLoad, offline } from './offline.svelte'
import { ApiError, apiSend, getMe, lastMe, login, LoginError, logout, reloadOnce, resetReloadGuard, SESSION_EXPIRED_EVENT } from './auth'

const me = {
  user: 'u',
  role: 'editor',
  method: 'login',
  csrf: 'tok123',
  authConfigured: true,
  loginEnabled: true,
}

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

beforeEach(() => resetReloadGuard())

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

test('apiSend sends JSON content type and CSRF token from the last Me', async () => {
  const f = vi.fn().mockResolvedValueOnce(json(200, me)).mockResolvedValueOnce(json(200, { ok: 1 }))
  vi.stubGlobal('fetch', f)
  await getMe()
  const out = await apiSend<{ ok: number }>('PUT', '/api/x', { a: 1 })
  expect(out).toEqual({ ok: 1 })
  const [url, init] = f.mock.calls[1]
  expect(url).toBe('/api/x')
  expect(init.method).toBe('PUT')
  expect(init.headers['Content-Type']).toBe('application/json')
  expect(init.headers['X-CSRF-Token']).toBe('tok123')
  expect(init.body).toBe('{"a":1}')
})

test('apiSend sets Content-Type on body-less DELETE and throws ApiError', async () => {
  const f = vi.fn().mockResolvedValueOnce(json(200, me)).mockResolvedValueOnce(json(409, { error: 'conflict' }))
  vi.stubGlobal('fetch', f)
  await getMe()
  const err = (await apiSend('DELETE', '/api/x').catch((e) => e)) as ApiError
  expect(f.mock.calls[1][1].headers['Content-Type']).toBe('application/json')
  expect(err).toBeInstanceOf(ApiError)
  expect(err.status).toBe(409)
  expect(err.body).toEqual({ error: 'conflict' })
})

test('getJSON with opaqueredirect reloads the page', async () => {
  const reload = vi.fn()
  vi.stubGlobal('location', { reload })
  const res = { type: 'opaqueredirect', status: 0, ok: false } as Response
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(res))
  await getDashboard().catch(() => {})
  expect(reload).toHaveBeenCalled()
})

test('401 on /api/dashboard fires ezdash:auth-required', async () => {
  const fn = vi.fn()
  window.addEventListener('ezdash:auth-required', fn)
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json(401, { error: 'login required' })))
  await expect(getDashboard()).rejects.toThrow('login required')
  window.removeEventListener('ezdash:auth-required', fn)
  expect(fn).toHaveBeenCalledTimes(1)
})

test('login maps 401 to invalid and 429 to rate', async () => {
  const f = vi
    .fn()
    .mockResolvedValueOnce(json(401, { error: 'invalid credentials' }))
    .mockResolvedValueOnce(json(429, {}))
    .mockResolvedValueOnce(json(500, {}))
    .mockResolvedValueOnce(new Response(null, { status: 204 }))
  vi.stubGlobal('fetch', f)
  const kind = async () => ((await login('a', 'b').catch((e) => e)) as LoginError).kind
  expect(await kind()).toBe('invalid')
  expect(await kind()).toBe('rate')
  expect(await kind()).toBe('other')
  await expect(login('a', 'b')).resolves.toBeUndefined()
  expect(f.mock.calls[0][1].headers['Content-Type']).toBe('application/json')
  expect(JSON.parse(f.mock.calls[0][1].body)).toEqual({ username: 'a', password: 'b' })
})

test('logout posts with CSRF token', async () => {
  const f = vi.fn().mockResolvedValueOnce(json(200, me)).mockResolvedValueOnce(new Response(null, { status: 204 }))
  vi.stubGlobal('fetch', f)
  await getMe()
  await logout()
  expect(f.mock.calls[1][0]).toBe('/api/auth/logout')
  expect(f.mock.calls[1][1].headers['X-CSRF-Token']).toBe('tok123')
})

test('two opaqueredirects within 30 s reload only once', async () => {
  const reload = vi.fn()
  vi.stubGlobal('location', { reload })
  const res = { type: 'opaqueredirect', status: 0, ok: false } as Response
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(res))
  await getDashboard().catch(() => {})
  await getDashboard().catch(() => {})
  expect(reloadOnce()).toBe(false)
  expect(reload).toHaveBeenCalledTimes(1)
})

test('401 flips the cached Me to role none', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValueOnce(json(200, me)).mockResolvedValueOnce(json(401, { error: 'login required' })))
  await getMe()
  await getDashboard().catch(() => {})
  expect(lastMe()?.role).toBe('none')
})

test('apiSend on 403 csrf error refreshes Me and retries once', async () => {
  const f = vi
    .fn()
    .mockResolvedValueOnce(json(200, me))
    .mockResolvedValueOnce(json(403, { error: 'invalid csrf token' }))
    .mockResolvedValueOnce(json(200, { ...me, csrf: 'new' }))
    .mockResolvedValueOnce(json(200, { ok: 1 }))
  vi.stubGlobal('fetch', f)
  await getMe()
  await expect(apiSend('PUT', '/api/x', {})).resolves.toEqual({ ok: 1 })
  expect(f.mock.calls[3][1].headers['X-CSRF-Token']).toBe('new')
})

test('without usable sessionStorage no reload happens and the expired notice fires', () => {
  const reload = vi.fn()
  vi.stubGlobal('location', { reload })
  vi.stubGlobal('sessionStorage', {
    getItem: () => {
      throw new Error('denied')
    },
    setItem: () => {
      throw new Error('denied')
    },
  })
  const fn = vi.fn()
  window.addEventListener(SESSION_EXPIRED_EVENT, fn)
  expect(reloadOnce()).toBe(false)
  window.removeEventListener(SESSION_EXPIRED_EVENT, fn)
  expect(reload).not.toHaveBeenCalled()
  expect(fn).toHaveBeenCalledTimes(1)
})

test('the 30 s guard also fires the expired notice', () => {
  vi.stubGlobal('location', { reload: vi.fn() })
  const fn = vi.fn()
  window.addEventListener(SESSION_EXPIRED_EVENT, fn)
  expect(reloadOnce()).toBe(true)
  expect(reloadOnce()).toBe(false)
  window.removeEventListener(SESSION_EXPIRED_EVENT, fn)
  expect(fn).toHaveBeenCalledTimes(1)
})

function stubCaches() {
  const c = { keys: vi.fn(async () => ['ezdash-v1', 'other']), delete: vi.fn(async () => true) }
  vi.stubGlobal('caches', c)
  return c
}

test('401 clears the offline cache', async () => {
  const c = stubCaches()
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json(401, { error: 'login required' })))
  await expect(getDashboard()).rejects.toThrow()
  await vi.waitFor(() => expect(c.delete).toHaveBeenCalledWith('ezdash-v1'))
  expect(c.delete).not.toHaveBeenCalledWith('other')
})

test('logout clears the offline cache', async () => {
  const c = stubCaches()
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, { status: 204 })))
  await logout()
  expect(c.delete).toHaveBeenCalledWith('ezdash-v1')
})

test('offline flag: cached response or network error sets it, a fresh response clears it', async () => {
  const f = vi
    .fn()
    .mockResolvedValueOnce(new Response('{}', { status: 200, headers: { 'X-Ezdash-Offline': '1' } }))
    .mockResolvedValueOnce(json(200, {}))
    .mockRejectedValueOnce(new TypeError('Failed to fetch'))
    .mockResolvedValueOnce(json(500, { error: 'boom' }))
  vi.stubGlobal('fetch', f)
  await getDashboard()
  expect(offline.value).toBe(true)
  await getDashboard()
  expect(offline.value).toBe(false)
  await expect(getDashboard()).rejects.toThrow(TypeError)
  expect(offline.value).toBe(true)
  await expect(getDashboard()).rejects.toThrow('boom')
  expect(offline.value).toBe(false)
})

test('getMe with role none clears the offline cache', async () => {
  localStorage.clear()
  const c = stubCaches()
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json(200, me)))
  await getMe()
  c.delete.mockClear()
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json(200, { ...me, user: '', role: 'none', csrf: '' })))
  await getMe()
  expect(c.delete).toHaveBeenCalledWith('ezdash-v1')
})

test('getMe clears the offline cache when the signed-in identity changes', async () => {
  localStorage.clear()
  const c = stubCaches()
  const f = vi.fn()
  vi.stubGlobal('fetch', f)
  f.mockResolvedValueOnce(json(200, me))
  await getMe()
  expect(c.delete).toHaveBeenCalledTimes(1) // no identity known yet: start clean
  c.delete.mockClear()
  f.mockResolvedValueOnce(json(200, me))
  await getMe()
  expect(c.delete).not.toHaveBeenCalled() // same account keeps its cache
  f.mockResolvedValueOnce(json(200, { ...me, user: 'other' }))
  await getMe()
  expect(c.delete).toHaveBeenCalledWith('ezdash-v1')
  c.delete.mockClear()
  f.mockResolvedValueOnce(json(200, { ...me, user: 'other', method: 'proxy' }))
  await getMe()
  expect(c.delete).toHaveBeenCalledWith('ezdash-v1')
})

test('needsLoad: live stream reloads while the view is from the offline cache', () => {
  offline.value = false
  expect(needsLoad(true)).toBe(false)
  expect(needsLoad(false)).toBe(true)
  offline.value = true
  expect(needsLoad(true)).toBe(true)
  offline.value = false
})

test('logout returns the provider end-session URL, ignoring non-http values', async () => {
  const end = 'https://auth.example.com/logout?client_id=ezdash'
  const f = vi
    .fn()
    .mockResolvedValueOnce(json(200, me))
    .mockResolvedValueOnce(json(200, { redirect: end }))
    .mockResolvedValueOnce(json(200, me))
    .mockResolvedValueOnce(json(200, { redirect: 'javascript:alert(1)' }))
  vi.stubGlobal('fetch', f)
  await getMe()
  expect(await logout()).toBe(end)
  await getMe()
  expect(await logout()).toBeNull()
})
