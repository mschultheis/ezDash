// Service worker registration and the offline cache (worker: public/sw.js).

const CACHE_PREFIX = 'ezdash-'

/** Registers /sw.js; a missing or failing service worker only costs offline support. */
export function registerSW(nav: Navigator = navigator): void {
  if (!nav || !('serviceWorker' in nav) || !nav.serviceWorker) return
  nav.serviceWorker.register('/sw.js').catch(() => {
    /* insecure context, private mode, …: the app works without it */
  })
}

/**
 * Drops all cached views (logout, 401): an offline start must never show data of a
 * signed-out account. Tells the active worker and deletes the caches from the window
 * too, so it also works while no worker controls the page.
 */
export async function clearOfflineCache(): Promise<void> {
  try {
    globalThis.navigator?.serviceWorker?.controller?.postMessage({ type: 'clear' })
  } catch {
    /* ignore */
  }
  try {
    const cs = globalThis.caches
    if (!cs) return
    const keys = await cs.keys()
    await Promise.all(keys.filter((k) => k.startsWith(CACHE_PREFIX)).map((k) => cs.delete(k)))
  } catch {
    /* Cache Storage unavailable */
  }
}

/** The worker answered from its cache because the network failed. */
export const isOfflineResponse = (r: Response): boolean => r.headers?.get('X-Ezdash-Offline') === '1'
