import { afterEach, expect, test, vi } from 'vitest'
import { clearOfflineCache, isOfflineResponse, registerSW } from './pwa'

afterEach(() => {
  vi.unstubAllGlobals()
})

function fakeCaches(names: string[]) {
  const set = new Set(names)
  return {
    set,
    keys: vi.fn(async () => [...set]),
    delete: vi.fn(async (n: string) => set.delete(n)),
  }
}

test('clearOfflineCache deletes ezdash-* caches and keeps others', async () => {
  const c = fakeCaches(['ezdash-v1', 'other'])
  vi.stubGlobal('caches', c)
  await clearOfflineCache()
  expect([...c.set]).toEqual(['other'])
  expect(c.delete).toHaveBeenCalledWith('ezdash-v1')
  expect(c.delete).not.toHaveBeenCalledWith('other')
})

test('clearOfflineCache tells the active worker to clear', async () => {
  vi.stubGlobal('caches', fakeCaches([]))
  const postMessage = vi.fn()
  vi.stubGlobal('navigator', { serviceWorker: { controller: { postMessage } } })
  await clearOfflineCache()
  expect(postMessage).toHaveBeenCalledWith({ type: 'clear' })
})

test('clearOfflineCache without Cache Storage or worker does not throw', async () => {
  vi.stubGlobal('caches', undefined)
  await expect(clearOfflineCache()).resolves.toBeUndefined()
  vi.stubGlobal('caches', { keys: async () => Promise.reject(new Error('denied')) })
  await expect(clearOfflineCache()).resolves.toBeUndefined()
})

test('isOfflineResponse reads X-Ezdash-Offline', () => {
  expect(isOfflineResponse(new Response('x', { headers: { 'X-Ezdash-Offline': '1' } }))).toBe(true)
  expect(isOfflineResponse(new Response('x'))).toBe(false)
})

test('registerSW registers /sw.js and ignores missing support and failures', async () => {
  const register = vi.fn().mockRejectedValue(new Error('insecure'))
  registerSW({ serviceWorker: { register } } as unknown as Navigator)
  expect(register).toHaveBeenCalledWith('/sw.js')
  await Promise.resolve()
  expect(() => registerSW({} as Navigator)).not.toThrow()
})
