import { getState } from './api'
import { reloadOnce } from './auth'
import type { TileState } from './types'

export interface StreamOptions {
  onState(s: TileState): void
  onConfig(): void
  onStatus(s: 'live' | 'reconnecting'): void
  /** back in the foreground or online again; called after the immediate reconnect */
  onResume?(): void
}

export interface StreamDeps {
  EventSource?: typeof EventSource
  doc?: Document
  /** target of `pageshow` and `online` */
  win?: Window
}

const MIN_DELAY = 1000
const MAX_DELAY = 30000

export function connect(opts: StreamOptions, deps: StreamDeps = {}): () => void {
  const ES = deps.EventSource ?? EventSource
  const doc = deps.doc ?? document
  const win = deps.win ?? window

  let es: EventSource | null = null
  let timer: ReturnType<typeof setTimeout> | null = null
  let delay = MIN_DELAY
  let disposed = false

  const closeStream = () => {
    if (es) {
      es.onopen = null
      es.onerror = null
      es.close()
      es = null
    }
  }

  const clearTimer = () => {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  }

  // An expired proxy session redirects to the IdP, which an EventSource cannot follow:
  // probe once per error and reload the page so the browser re-authenticates.
  const probeAuth = async () => {
    try {
      const res = await fetch('/api/auth/me', { redirect: 'manual' })
      if (!disposed && (res.type === 'opaqueredirect' || res.status === 0)) reloadOnce()
    } catch {
      /* server unreachable: the backoff handles it */
    }
  }

  const open = () => {
    if (disposed) return
    closeStream()
    const cur = new ES('/api/stream')
    es = cur
    cur.onopen = () => {
      delay = MIN_DELAY
      opts.onStatus('live')
    }
    cur.onerror = () => {
      closeStream()
      void probeAuth()
      opts.onStatus('reconnecting')
      clearTimer()
      timer = setTimeout(() => {
        timer = null
        open()
      }, delay)
      delay = Math.min(delay * 2, MAX_DELAY)
    }
    cur.addEventListener('state', (e) => {
      let s: TileState
      try {
        s = JSON.parse((e as MessageEvent).data) as TileState
      } catch {
        return
      }
      opts.onStatus('live')
      opts.onState(s)
    })
    cur.addEventListener('config', () => opts.onConfig())
  }

  // Foreground again (tab visible, restored from the back/forward cache) or back
  // online: reconnect now instead of waiting for the backoff, then refresh.
  const resume = () => {
    if (disposed) return
    clearTimer()
    open()
    getState()
      .then((states) => {
        if (!disposed) states.forEach((s) => opts.onState(s))
      })
      .catch(() => {
        /* stream state events will catch up */
      })
    opts.onResume?.()
  }

  const onVisibility = () => {
    if (doc.visibilityState === 'visible') resume()
  }
  const onPageShow = (e: Event) => {
    if ((e as PageTransitionEvent).persisted) resume()
  }

  doc.addEventListener('visibilitychange', onVisibility)
  win.addEventListener('pageshow', onPageShow)
  win.addEventListener('online', resume)
  open()

  return () => {
    disposed = true
    clearTimer()
    closeStream()
    doc.removeEventListener('visibilitychange', onVisibility)
    win.removeEventListener('pageshow', onPageShow)
    win.removeEventListener('online', resume)
  }
}
