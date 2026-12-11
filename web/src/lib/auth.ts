import { clearOfflineCache } from './pwa'
import type { Me } from './types'

export class ApiError extends Error {
  constructor(
    public status: number,
    public body: unknown,
    /** Retry-After of the answer in seconds (429) */
    public retryAfter?: number,
  ) {
    super(
      body && typeof (body as { error?: unknown }).error === 'string'
        ? (body as { error: string }).error
        : `HTTP ${status}`,
    )
    this.name = 'ApiError'
  }
}

export class LoginError extends Error {
  constructor(public kind: 'invalid' | 'rate' | 'other') {
    super(kind)
    this.name = 'LoginError'
  }
}

export const AUTH_REQUIRED_EVENT = 'ezdash:auth-required'

let current: Me | null = null

const RELOAD_KEY = 'ezdash.reloadAt'
const RELOAD_MIN_GAP = 30_000
let lastReload = 0

/** Test hook: forget earlier reloads. */
export function resetReloadGuard() {
  lastReload = 0
  try {
    sessionStorage.removeItem(RELOAD_KEY)
  } catch {
    /* ignore */
  }
}

/** The most recently loaded Me (CSRF token source). */
export const lastMe = (): Me | null => current

export const SESSION_EXPIRED_EVENT = 'ezdash:session-expired'

/**
 * Reloads the page, at most once per 30 s (a redirect loop at the IdP must not
 * make the page reload forever). Without usable sessionStorage the guard cannot
 * survive a reload, so no automatic reload happens at all. Whenever the reload is
 * withheld, `ezdash:session-expired` fires so the UI can offer a manual reload.
 */
export function reloadOnce(): boolean {
  const now = Date.now()
  try {
    const last = Math.max(lastReload, Number(sessionStorage.getItem(RELOAD_KEY)) || 0)
    if (last && now - last < RELOAD_MIN_GAP) throw new Error('throttled')
    sessionStorage.setItem(RELOAD_KEY, String(now))
  } catch {
    window.dispatchEvent(new Event(SESSION_EXPIRED_EVENT))
    return false
  }
  lastReload = now
  location.reload()
  return true
}

/**
 * Detects a lost session. An expired proxy session answers with a redirect to the
 * IdP (opaqueredirect / status 0): reload so the browser follows it. A 401 fires
 * `ezdash:auth-required`. Returns true when the response was handled this way.
 */
export function handleAuthLost(res: Response): boolean {
  if (res.type === 'opaqueredirect' || res.status === 0) {
    reloadOnce()
    return true
  }
  if (res.status === 401) {
    if (current) current = { ...current, user: '', role: 'none', csrf: '' }
    void clearOfflineCache() // no cached views of a signed-out session
    window.dispatchEvent(new Event(AUTH_REQUIRED_EVENT))
    return true
  }
  return false
}

async function readBody(res: Response): Promise<unknown> {
  try {
    return await res.json()
  } catch {
    return null
  }
}

export async function getMe(): Promise<Me> {
  const res = await fetch('/api/auth/me', { headers: { Accept: 'application/json' }, redirect: 'manual' })
  if (res.type === 'opaqueredirect' || res.status === 0) {
    reloadOnce()
    throw new ApiError(0, null)
  }
  if (!res.ok) throw new ApiError(res.status, await readBody(res))
  current = (await res.json()) as Me
  await guardOfflineCache(current)
  return current
}

const IDENTITY_KEY = 'ezdash.identity'

/**
 * Cached views belong to one identity. Signed out (role none, e.g. a session that
 * expired server-side) or a different account than last time: drop the cache.
 * Without usable localStorage the identity is unknown and the cache is dropped too.
 */
async function guardOfflineCache(me: Me): Promise<void> {
  const id = me.role === 'none' ? '' : `${me.user}|${me.method}`
  let last: string | null = null
  try {
    last = localStorage.getItem(IDENTITY_KEY)
    localStorage.setItem(IDENTITY_KEY, id)
  } catch {
    last = null
  }
  if (me.role === 'none' || last !== id) await clearOfflineCache()
}

export async function login(username: string, password: string): Promise<void> {
  let res: Response
  try {
    res = await fetch('/api/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username, password }),
    })
  } catch {
    throw new LoginError('other')
  }
  if (res.ok) return
  throw new LoginError(res.status === 401 ? 'invalid' : res.status === 429 ? 'rate' : 'other')
}

export async function apiSend<T>(method: string, url: string, body?: unknown, retried = false): Promise<T> {
  const headers: Record<string, string> = {
    Accept: 'application/json',
    'Content-Type': 'application/json',
  }
  if (current?.csrf) headers['X-CSRF-Token'] = current.csrf
  const res = await fetch(url, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    redirect: 'manual',
  })
  if (res.type === 'opaqueredirect' || res.status === 0) {
    reloadOnce()
    throw new ApiError(0, null)
  }
  if (res.status === 401) handleAuthLost(res)
  if (!res.ok) {
    const b = await readBody(res)
    // Stale CSRF token (e.g. session renewed in another tab): refresh Me, retry once.
    if (res.status === 403 && !retried && /csrf/i.test(JSON.stringify(b ?? ''))) {
      await getMe()
      return apiSend<T>(method, url, body, true)
    }
    const ra = Number(res.headers.get('Retry-After'))
    throw new ApiError(res.status, b, Number.isFinite(ra) && ra > 0 ? ra : undefined)
  }
  if (res.status === 204) return undefined as T
  return (await readBody(res)) as T
}

/** Where the OIDC sign-in starts (a full-page navigation, not a fetch). */
export const OIDC_LOGIN_URL = '/api/auth/oidc/login'

/**
 * Signs out. Returns the provider's end-session URL when an OIDC session should
 * also end there (auth.oidc.provider_logout); the caller navigates to it.
 */
export async function logout(): Promise<string | null> {
  const res = await apiSend<{ redirect?: unknown } | undefined>('POST', '/api/auth/logout')
  current = null
  await clearOfflineCache()
  const r = res?.redirect
  return typeof r === 'string' && /^https?:\/\//i.test(r) ? r : null
}
