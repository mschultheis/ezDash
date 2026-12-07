import type { Me } from './types'

export class ApiError extends Error {
  constructor(
    public status: number,
    public body: unknown,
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

/** The most recently loaded Me (CSRF token source). */
export const lastMe = (): Me | null => current

/**
 * Detects a lost session. An expired proxy session answers with a redirect to the
 * IdP (opaqueredirect / status 0): reload so the browser follows it. A 401 fires
 * `ezdash:auth-required`. Returns true when the response was handled this way.
 */
export function handleAuthLost(res: Response): boolean {
  if (res.type === 'opaqueredirect' || res.status === 0) {
    location.reload()
    return true
  }
  if (res.status === 401) {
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
    location.reload()
    throw new ApiError(0, null)
  }
  if (!res.ok) throw new ApiError(res.status, await readBody(res))
  current = (await res.json()) as Me
  return current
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

export async function apiSend<T>(method: string, url: string, body?: unknown): Promise<T> {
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
    location.reload()
    throw new ApiError(0, null)
  }
  if (res.status === 401) handleAuthLost(res)
  if (!res.ok) throw new ApiError(res.status, await readBody(res))
  if (res.status === 204) return undefined as T
  return (await readBody(res)) as T
}

export async function logout(): Promise<void> {
  await apiSend<void>('POST', '/api/auth/logout')
  current = null
}
