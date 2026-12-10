import { handleAuthLost } from './auth'
import { iconPrefs } from './iconprefs.svelte'
import { offline } from './offline.svelte'
import { isOfflineResponse } from './pwa'
import type { Dashboard, RangeResult, TileState } from './types'

async function getJSON<T>(url: string, signal?: AbortSignal): Promise<T> {
  let res: Response
  try {
    res = await fetch(url, { headers: { Accept: 'application/json' }, signal, redirect: 'manual' })
  } catch (e) {
    if (e instanceof TypeError) offline.value = true // network down and nothing cached
    throw e
  }
  offline.value = isOfflineResponse(res)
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

export const getDashboard = async (): Promise<Dashboard> => {
  const d = await getJSON<Dashboard>('/api/dashboard')
  iconPrefs.style = d.icon_style === 'brand' ? 'brand' : 'mono'
  return d
}

export const getState = (): Promise<TileState[]> => getJSON('/api/state')

export const getRange = (id: string, range = '6h', signal?: AbortSignal): Promise<RangeResult> =>
  getJSON(
    `/api/tiles/${encodeURIComponent(id)}/range?range=${encodeURIComponent(range)}`,
    signal,
  )
