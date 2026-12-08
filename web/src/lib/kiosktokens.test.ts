import { afterEach, expect, test, vi } from 'vitest'
import { ApiError, getMe } from './auth'
import { createKioskToken, kioskTokenError, kioskURL, missingProfile, revokeAndReload, revokeKioskToken } from './kiosktokens'
import { S5 } from './strings_m5'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

test('kioskURL puts the token in the fragment', () => {
  expect(kioskURL('https://dash.example', 'rack', 'ezk_x')).toBe('https://dash.example/kiosk/rack#token=ezk_x')
})

test('createKioskToken POSTs JSON with the CSRF header', async () => {
  const j = (status: number, b: unknown) =>
    new Response(JSON.stringify(b), { status, headers: { 'Content-Type': 'application/json' } })
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce(j(200, { user: 'u', role: 'editor', method: 'login', csrf: 'tok123' }))
    .mockResolvedValueOnce(j(201, { id: 'a', name: 'n', profile: 'rack', created: 't', token: 'ezk_x' }))
  vi.stubGlobal('fetch', fetchMock)
  await getMe()
  const r = await createKioskToken('n', 'rack')
  expect(r.token).toBe('ezk_x')
  const [url, init] = fetchMock.mock.calls[1]
  expect(url).toBe('/api/editor/kiosk-tokens')
  expect(init.method).toBe('POST')
  expect(init.headers['Content-Type']).toBe('application/json')
  expect(init.headers['X-CSRF-Token']).toBe('tok123')
  expect(JSON.parse(init.body)).toEqual({ name: 'n', profile: 'rack' })
})

test('revokeKioskToken sends DELETE', async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
  vi.stubGlobal('fetch', fetchMock)
  await revokeKioskToken('a/b')
  expect(fetchMock.mock.calls[0][0]).toBe('/api/editor/kiosk-tokens/a%2Fb')
  expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
})

test('error statuses map to German messages', () => {
  expect(kioskTokenError(new ApiError(400, null))).toBe(S5.tokenBadName)
  expect(kioskTokenError(new ApiError(409, null))).toBe(S5.tokenLimit)
  expect(kioskTokenError(new ApiError(422, null))).toBe(S5.tokenUnknownProfile)
  expect(kioskTokenError(new ApiError(404, null))).toBe(S5.tokenDisabled)
  expect(kioskTokenError(new ApiError(503, null))).toBe(S5.tokenConfigUnavailable)
  expect(kioskTokenError(new Error('x'))).toBe(S5.tokenFailed)
})

test('revokeAndReload: a token already gone gets its own message and the list is reloaded', async () => {
  const j = (status: number, b: unknown) =>
    new Response(JSON.stringify(b), { status, headers: { 'Content-Type': 'application/json' } })
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce(j(404, { error: 'kiosk token not found' }))
    .mockResolvedValueOnce(j(200, [{ id: 'b', name: 'B', profile: 'rack', created: 't' }]))
  vi.stubGlobal('fetch', fetchMock)
  const r = await revokeAndReload('a')
  expect(r.error).toBe(S5.tokenNotFound)
  expect(r.tokens).toEqual([{ id: 'b', name: 'B', profile: 'rack', created: 't' }])
  expect(fetchMock.mock.calls[1][1]?.method ?? 'GET').toBe('GET')

  // Success: no error, fresh list.
  fetchMock.mockReset()
  fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 })).mockResolvedValueOnce(j(200, []))
  expect(await revokeAndReload('b')).toEqual({ tokens: [], error: null })

  // Other failures keep their message and still reload.
  fetchMock.mockReset()
  fetchMock.mockResolvedValueOnce(j(500, {})).mockResolvedValueOnce(j(200, []))
  expect(await revokeAndReload('c')).toEqual({ tokens: [], error: S5.tokenFailed })
})

test('missingProfile marks tokens whose profile is no longer configured', () => {
  const t = { id: 'a', name: 'A', profile: 'wall', created: 't' }
  expect(missingProfile(t, { rack: {} as never })).toBe(true)
  expect(missingProfile({ ...t, profile: 'rack' }, { rack: {} as never })).toBe(false)
})
