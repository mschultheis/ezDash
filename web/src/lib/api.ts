import { handleAuthLost } from './auth'
import type { Dashboard, RangeResult, TileState } from './types'

async function getJSON<T>(url: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(url, { headers: { Accept: 'application/json' }, signal, redirect: 'manual' })
  if (handleAuthLost(res)) throw new Error(res.status === 401 ? 'login required' : 'session expired')
  if (!res.ok) {
    let msg = `${res.status} ${res.statusText}`.trim()
    try {
      const body = await res.json()
      if (body && typeof body.error === 'string') msg = body.error
    } catch {
      /* keep status text */
    }
    throw new Error(msg)
  }
  return (await res.json()) as T
}

export const getDashboard = (): Promise<Dashboard> => getJSON('/api/dashboard')

export const getState = (): Promise<TileState[]> => getJSON('/api/state')

export const getRange = (id: string, range = '6h', signal?: AbortSignal): Promise<RangeResult> =>
  getJSON(
    `/api/tiles/${encodeURIComponent(id)}/range?range=${encodeURIComponent(range)}`,
    signal,
  )
