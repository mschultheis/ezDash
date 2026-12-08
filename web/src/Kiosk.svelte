<script lang="ts">
  // Kiosk view for wall and rack displays at /kiosk/<profile>: full screen, no
  // scrolling, screens rotate on their own. Tap = next screen and pause; long
  // press on a tile = detail view that closes itself; a new error jumps to its
  // screen.
  import { onMount } from 'svelte'
  import KioskScreen from './components/kiosk/KioskScreen.svelte'
  import KioskStatus from './components/kiosk/KioskStatus.svelte'
  import TileDetail from './components/TileDetail.svelte'
  import { getDashboard, getState } from './lib/api'
  import { AUTH_REQUIRED_EVENT, getMe } from './lib/auth'
  import {
    ErrorWatch,
    KIOSK_COLS,
    LONG_PRESS_MS,
    addressWithoutHash,
    STATUS_BAR,
    kioskRows,
    kioskSession,
    kioskTiles,
    longPressReady,
    meRetryDelay,
    paginate,
    pressKind,
    profileFromPath,
    singleFlight,
    tokenAction,
    tokenFromHash,
  } from './lib/kiosk'
  import { needsLoad, offline } from './lib/offline.svelte'
  import { mergeStates } from './lib/states'
  import { S } from './lib/strings'
  import { S5 } from './lib/strings_m5'
  import { connect } from './lib/stream'
  import { reloadTheme } from './lib/theme'
  import type { Conn, Dashboard, Me, TileState } from './lib/types'

  /** shortest rotation interval in seconds */
  const MIN_INTERVAL = 5

  const profile = profileFromPath(location.pathname)

  let me = $state<Me | null>(null)
  let dashboard = $state<Dashboard | null>(null)
  let states: Record<string, TileState> = $state({})
  let conn = $state<Conn>('connecting')
  let loadError = $state<string | null>(null)
  let tokenError = $state<string | null>(null)
  /** a token from the address that waits for the user's confirmation (never persisted) */
  let pendingToken = $state<string | null>(null)
  /** the pending token waits for /api/auth/me (shown as "Verbinde…", not the confirm button) */
  let tokenWait = $state(false)
  let height = $state(typeof window === 'undefined' ? 800 : window.innerHeight)

  let active = $state(0)
  let paused = $state(false)
  /** bumped to restart the rotation timer */
  let cycle = $state(0)
  let detailId = $state<string | null>(null)

  const kiosk = $derived(profile && dashboard ? (dashboard.kiosks?.[profile] ?? null) : null)
  const rows = $derived(kioskRows(height, STATUS_BAR, kiosk?.rows ?? 0))
  const screens = $derived(dashboard && kiosk ? paginate(kioskTiles(dashboard, kiosk), KIOSK_COLS, rows) : [])
  const shownStates = $derived(screens.flat().flatMap((p) => (states[p.tile.id] ? [states[p.tile.id]] : [])))
  const detailTile = $derived(detailId ? (screens.flat().find((p) => p.tile.id === detailId)?.tile ?? null) : null)

  // Fewer screens after a resize or config change: stay in range.
  $effect(() => {
    if (active >= screens.length && active > 0) active = 0
  })
  // The tile of an open detail view is gone (config change): close it.
  $effect(() => {
    if (detailId && !detailTile) detailId = null
  })

  // ---- rotation ----

  function next() {
    if (screens.length > 0) active = (active + 1) % screens.length
  }

  // Primitives, so a reload with an unchanged config does not restart the timer.
  const screenCount = $derived(screens.length)
  const intervalMs = $derived(kiosk ? Math.max(MIN_INTERVAL, kiosk.interval) * 1000 : 0)
  const pauseMs = $derived(kiosk ? kiosk.pause * 1000 : 0)
  const detailOpen = $derived(!!detailId)

  $effect(() => {
    void cycle
    if (!intervalMs || detailOpen) return // no change while the detail view is open
    if (!paused && screenCount < 2) return
    const ms = paused ? pauseMs : intervalMs
    const t = setTimeout(() => {
      if (paused) {
        paused = false
        jumpToPending() // an error that came in during the pause
      } else next()
      cycle++
    }, ms)
    return () => clearTimeout(t)
  })

  // ---- new errors jump to their screen ----

  const errors = new ErrorWatch()

  /** Jumps to the first pending new error unless paused or the detail view is open. */
  function jumpToPending() {
    if (paused || detailId || !errors.pending.length) return
    const i = errors.take(screens)
    if (i < 0) return
    active = i
    cycle++ // the interval starts anew
  }

  // ---- gestures ----

  let press: { id: number; x: number; y: number; t: number; moved: number; tile: string | null; timer: ReturnType<typeof setTimeout> } | null =
    null

  function endPress() {
    if (press) clearTimeout(press.timer)
    press = null
  }

  function onpointerdown(e: PointerEvent) {
    if (detailId || !e.isPrimary) return
    endPress()
    const tile = e.target instanceof Element ? (e.target.closest<HTMLElement>('[data-tile]')?.dataset.tile ?? null) : null
    const p = {
      id: e.pointerId,
      x: e.clientX,
      y: e.clientY,
      t: performance.now(),
      moved: 0,
      tile,
      timer: setTimeout(() => {
        // Held long enough (the timer guarantees it) without moving: open
        // the tile's detail view.
        if (press !== p || !longPressReady(p.moved)) return
        press = null
        if (p.tile) detailId = p.tile
      }, LONG_PRESS_MS),
    }
    press = p
  }

  function onpointermove(e: PointerEvent) {
    // Only movement of a pressed pointer counts; mouse hover is ignored.
    if (!press || e.pointerId !== press.id) return
    press.moved = Math.max(press.moved, Math.hypot(e.clientX - press.x, e.clientY - press.y))
  }

  function onpointerup(e: PointerEvent) {
    if (!press || e.pointerId !== press.id) return
    const p = press
    endPress()
    const moved = Math.max(p.moved, Math.hypot(e.clientX - p.x, e.clientY - p.y))
    const kind = pressKind(performance.now() - p.t, moved)
    if (!kind || detailId) return
    if (kind === 'long') {
      // Released after the threshold before the (late) timer fired.
      if (p.tile) detailId = p.tile
      return
    }
    next()
    paused = true
    cycle++ // the pause starts anew
  }

  // ---- data ----

  let loadSeq = 0

  async function loadMe() {
    try {
      me = await getMe()
    } catch {
      /* keep the previous state; the dashboard load reports the error */
    }
  }

  async function load() {
    const seq = ++loadSeq
    try {
      const [d, st] = await Promise.all([getDashboard(), getState()])
      if (seq !== loadSeq) return
      dashboard = d
      states = mergeStates(states, st)
      loadError = null
      if (d.title) document.title = d.title
      errors.seed(Object.values(states)) // the first load seeds, later ones update
      jumpToPending()
    } catch (e) {
      if (seq !== loadSeq) return
      loadError = e instanceof Error ? e.message : String(e)
    }
  }

  let liveLoad = false
  function loadOnLive() {
    if (liveLoad) return
    liveLoad = true
    void load().finally(() => (liveLoad = false))
  }

  let stopStreamFn: (() => void) | null = null

  function startStream() {
    stopStreamFn?.()
    stopStreamFn = connect({
      onState(s) {
        states[s.id] = s
        errors.update([s])
        jumpToPending()
      },
      onConfig() {
        reloadTheme()
        void load()
      },
      onResume() {
        if (me?.role !== 'none') void load()
      },
      onStatus(s) {
        conn = s
        if (s !== 'live') return
        if (!me || pendingToken) void refreshMe().then(() => {
          if (me && me.role !== 'none' && needsLoad(!!dashboard)) loadOnLive()
        })
        else if (me.role !== 'none' && needsLoad(!!dashboard)) loadOnLive()
      },
    })
  }

  /** Exchanges token for the kiosk cookie. */
  async function exchange(token: string) {
    const r = await kioskSession(token)
    tokenError = r === 'ok' ? null : r === 'invalid' ? S5.kioskTokenInvalid : r === 'rate' ? S5.kioskTokenRate : S5.kioskTokenFailed
  }

  /**
   * Takes a `#token=` from the address into component state and strips it
   * from the address bar and the history; true if there was one.
   */
  function takeToken(): boolean {
    const token = tokenFromHash(location.hash)
    if (!token) return false
    history.replaceState(null, '', addressWithoutHash(location))
    pendingToken = token
    tokenWait = true
    return true
  }

  // /api/auth/me retries while a pending token waits for a known identity.
  let meRetry: ReturnType<typeof setTimeout> | null = null
  let meRetries = 0
  function clearMeRetry() {
    if (meRetry) clearTimeout(meRetry)
    meRetry = null
    meRetries = 0
  }
  function scheduleMeRetry() {
    if (meRetry || disposed) return
    meRetry = setTimeout(() => {
      meRetry = null
      meRetries++
      void refreshMe()
    }, meRetryDelay(meRetries))
  }

  /**
   * Decides on the pending token with the current identity (tokenAction):
   * exchange it, show the confirm button, or wait for /api/auth/me.
   * True if it was exchanged.
   */
  async function resolvePending(): Promise<boolean> {
    const token = pendingToken
    if (!token) return false
    const a = tokenAction(me?.role, me?.method)
    if (a === 'wait') {
      tokenWait = true
      scheduleMeRetry()
      return false
    }
    clearMeRetry()
    if (a === 'confirm') {
      tokenWait = false
      return false
    }
    pendingToken = null
    tokenWait = false
    await exchange(token)
    return true
  }

  /** Reloads me and re-runs the token decision; restarts after an exchange. */
  async function refreshMe() {
    await loadMe()
    if (pendingToken && (await resolvePending())) await start()
  }

  async function confirmToken() {
    const token = pendingToken
    if (!token) return
    pendingToken = null
    clearMeRetry()
    await exchange(token)
    await start()
  }

  /** (Re)start after a sign-in change: stream and data under the current cookie. */
  async function start() {
    await loadMe()
    // The stream starts after a token exchange, so it carries the kiosk cookie.
    if (await resolvePending()) await loadMe()
    startStream()
    if (me && me.role !== 'none') void load()
  }

  async function init() {
    takeToken()
    await start()
  }

  // ---- wake lock ----

  let wakeLock: WakeLockSentinel | null = null
  let disposed = false
  // One request at a time: visibility changes and release events can overlap.
  const keepAwake = singleFlight(requestWakeLock)
  async function requestWakeLock() {
    if (disposed || (wakeLock && !wakeLock.released)) return
    let s: WakeLockSentinel | undefined
    try {
      s = await navigator.wakeLock?.request('screen')
    } catch {
      return /* not supported or refused: ignore */
    }
    if (!s) return
    if (disposed) {
      void s.release().catch(() => {}) // unmounted while the request was pending
      return
    }
    wakeLock = s
    s.addEventListener('release', () => {
      if (wakeLock === s) wakeLock = null
      // Released by the system while still shown: ask again (delayed, no tight loop).
      setTimeout(() => {
        if (!disposed && document.visibilityState === 'visible') void keepAwake()
      }, 1000)
    })
  }

  onMount(() => {
    if (!profile) return
    void init()
    void keepAwake()
    // A token pasted into the address of an open kiosk arrives without a reload.
    const onHash = () => (takeToken() ? void refreshMe() : undefined)
    window.addEventListener('hashchange', onHash)
    const onVisible = () => {
      if (document.visibilityState === 'visible') void keepAwake()
    }
    document.addEventListener('visibilitychange', onVisible)
    const onAuthRequired = () => void refreshMe()
    window.addEventListener(AUTH_REQUIRED_EVENT, onAuthRequired)
    return () => {
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('hashchange', onHash)
      window.removeEventListener(AUTH_REQUIRED_EVENT, onAuthRequired)
      stopStreamFn?.()
      stopStreamFn = null
      endPress()
      disposed = true
      clearMeRetry()
      void wakeLock?.release().catch(() => {})
    }
  })

  const message = $derived.by(() => {
    if (!profile) return S5.kioskBadPath
    if (me?.role === 'none') return tokenError ?? S5.kioskNeedsToken
    if (dashboard && !kiosk) return S5.kioskUnknown(profile)
    if (dashboard && kiosk && screens.length === 0) return S5.kioskEmpty
    if (!dashboard) return loadError ?? S.loading
    return null
  })
</script>

<svelte:window bind:innerHeight={height} oncontextmenu={(e) => e.preventDefault()} />

<div
  class="kiosk ez-kiosk-view"
  role="presentation"
  {onpointerdown}
  {onpointermove}
  {onpointerup}
  onpointercancel={endPress}
>
  <KioskStatus
    title={dashboard?.title || 'ezDash'}
    states={shownStates}
    {conn}
    offline={offline.value}
    screens={screens.length}
    {active}
    {paused}
    configError={dashboard?.configError ?? null}
  />
  {#if pendingToken && tokenWait}
    <p class="msg" role="status">{S5.kioskConnecting}</p>
  {:else if pendingToken}
    <div class="msg confirm" role="presentation" onpointerdown={(e) => e.stopPropagation()} onpointerup={(e) => e.stopPropagation()}>
      <p role="alert">{S5.kioskConfirm}</p>
      <button type="button" onclick={confirmToken}>{S5.kioskConfirmButton}</button>
    </div>
  {:else if message}
    <p class="msg" role="alert">{message}</p>
  {:else if screens[active]}
    <KioskScreen screen={screens[active]} {rows} {states} />
  {/if}
</div>
{#if detailTile && kiosk}
  {#key `${detailTile.id}|${detailTile.widget}|${detailTile.sparkline}|${detailTile.series.length}`}
    <TileDetail
      tile={detailTile}
      state={states[detailTile.id]}
      autoClose={kiosk.detailTimeout * 1000}
      useHistory={false}
      onclose={() => {
        detailId = null
        cycle++
        jumpToPending() // an error that came in while the detail view was open
      }}
    />
  {/key}
{/if}

<style>
  /* The whole document is the kiosk: no cursor, no scrolling, no selection. */
  :global(html.ez-kiosk),
  :global(html.ez-kiosk body) {
    overflow: hidden;
    height: 100%;
  }
  :global(html.ez-kiosk body) {
    padding: 0;
    min-height: 0;
  }
  :global(html.ez-kiosk),
  :global(html.ez-kiosk *) {
    cursor: none !important;
    user-select: none;
    -webkit-user-select: none;
    -webkit-touch-callout: none;
  }
  .kiosk {
    height: 100vh;
    height: 100dvh;
    overflow: hidden;
    display: flex;
    flex-direction: column;
    touch-action: none;
  }
  .msg {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    margin: 0;
    padding: 24px;
    text-align: center;
    font-size: 20px;
    color: var(--ez-muted);
  }
  .confirm {
    flex-direction: column;
    gap: 16px;
  }
  .confirm p {
    margin: 0;
  }
  .confirm,
  .confirm * {
    cursor: auto !important;
  }
  .confirm button {
    font: inherit;
    font-size: 18px;
    color: var(--ez-text);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 44px;
    min-width: 44px;
    padding: 0 var(--ez-space-4);
    cursor: pointer !important;
  }
</style>
