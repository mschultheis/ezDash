/* ezDash service worker: app shell and last view offline.
 * Classic script without a build step (web/public is copied to dist as-is).
 * Never cached: non-GET, other origins, /api/auth/*, /api/editor/*, /api/stream,
 * /api/kiosk/* and every response other than 200 basic. */
'use strict'

/**
 * Routing decision for one request (pure; loaded by src/lib/sw.test.ts).
 * @param {URL} url
 * @param {string} method
 * @returns {'bypass' | 'cache-first' | 'network-first'}
 */
function swStrategy(url, method) {
  if (method !== 'GET' || url.origin !== self.location.origin) return 'bypass'
  const p = url.pathname
  if (p.startsWith('/api/')) {
    if (
      p === '/api/dashboard' ||
      p === '/api/state' ||
      p === '/api/theme.css' ||
      p === '/api/custom.css' ||
      /^\/api\/tiles\/[^/]+\/range$/.test(p)
    )
      return 'network-first'
    if (p.startsWith('/api/icons/')) return 'network-first' // revalidated; cache only as offline fallback
    return 'bypass' // auth, editor, stream, kiosk and anything unknown
  }
  if (p.startsWith('/assets/') || p.startsWith('/icons/') || p === '/icon.svg' || p === '/manifest.webmanifest')
    return 'cache-first'
  return 'network-first' // navigation: the SPA shell
}

const CACHE = 'ezdash-v1'
const PREFIX = 'ezdash-'

/** Cache key: path + query; the CSS cache-bust `v` is dropped so offline still finds a theme. */
function cacheKey(url) {
  if (url.pathname === '/api/theme.css' || url.pathname === '/api/custom.css') {
    const q = new URLSearchParams(url.search)
    q.delete('v')
    const s = q.toString()
    return url.pathname + (s ? '?' + s : '')
  }
  return url.pathname + url.search
}

const storable = (res) => res.status === 200 && res.type === 'basic'
const isHTML = (res) => (res.headers.get('Content-Type') || '').startsWith('text/html')

// Bumped by every clear: a fetch started before a clear (e.g. before logout) must
// not refill the cache with the old account's data when it completes.
let generation = 0

function put(key, res, gen = generation) {
  if (gen !== generation) return Promise.resolve()
  return caches.open(CACHE).then((c) => (gen === generation ? c.put(key, res) : undefined))
}

function match(key) {
  return caches.open(CACHE).then((c) => c.match(key))
}

/** A cached response marked as served offline (new Response with copied headers). */
function markOffline(res) {
  const headers = new Headers(res.headers)
  headers.set('X-Ezdash-Offline', '1')
  return new Response(res.body, { status: res.status, statusText: res.statusText, headers })
}

function clearAll() {
  generation++
  return caches.keys().then((keys) => Promise.all(keys.filter((k) => k.startsWith(PREFIX)).map((k) => caches.delete(k))))
}

async function cacheFirst(event, key) {
  const gen = generation
  const hit = await match(key)
  if (hit) return hit
  const res = await fetch(event.request)
  // never an HTML answer: the SPA fallback for a missing asset would stick forever
  if (storable(res) && !isHTML(res)) event.waitUntil(put(key, res.clone(), gen))
  return res
}

async function networkFirst(event, key, navigate) {
  const gen = generation
  let res
  try {
    res = await fetch(event.request)
  } catch (err) {
    const hit = await match(key)
    if (!hit) throw err
    return markOffline(hit)
  }
  // Every SPA route serves index.html: keep the newest shell under "/".
  if (storable(res) && (!navigate || isHTML(res))) event.waitUntil(put(key, res.clone(), gen))
  return res
}

/** Same-origin /assets/ files referenced by the shell (src/href attributes). */
function shellAssets(html) {
  const out = new Set()
  for (const m of html.matchAll(/\b(?:src|href)=["'](\/assets\/[^"'?#]+)["']/g)) out.add(m[1])
  return [...out]
}

/** Best effort: the shell and its assets, so an offline start after one visit works. */
async function precache() {
  const gen = generation
  const res = await fetch('/')
  if (!storable(res)) return
  const html = await res.clone().text()
  await put('/', res, gen)
  await Promise.all(
    shellAssets(html).map((p) =>
      fetch(p)
        .then((r) => (storable(r) && !isHTML(r) ? put(p, r, gen) : undefined))
        .catch(() => undefined),
    ),
  )
}

self.addEventListener('install', (event) => {
  self.skipWaiting()
  // A failure (e.g. an auth proxy redirect) must not fail the install: the first
  // navigation fills the cache instead.
  event.waitUntil(precache().catch(() => undefined))
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k.startsWith(PREFIX) && k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  )
})

self.addEventListener('message', (event) => {
  if (event.data && event.data.type === 'clear') event.waitUntil(clearAll())
})

self.addEventListener('fetch', (event) => {
  const req = event.request
  const url = new URL(req.url)
  const strategy = swStrategy(url, req.method)
  if (strategy === 'bypass') return
  if (strategy === 'cache-first') {
    event.respondWith(cacheFirst(event, cacheKey(url)))
    return
  }
  const navigate = req.mode === 'navigate'
  event.respondWith(networkFirst(event, navigate ? '/' : cacheKey(url), navigate))
})
