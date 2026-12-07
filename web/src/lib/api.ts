import type { Dashboard, RangeResult, TileState } from './types'

async function getJSON<T>(url: string): Promise<T> {
  const res = await fetch(url, { headers: { Accept: 'application/json' } })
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

export const getRange = (id: string, range = '6h'): Promise<RangeResult> =>
  getJSON(`/api/tiles/${encodeURIComponent(id)}/range?range=${encodeURIComponent(range)}`)
