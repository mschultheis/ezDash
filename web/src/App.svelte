<script lang="ts">
  import { onMount } from 'svelte'
  import Banner from './components/Banner.svelte'
  import Grid from './components/Grid.svelte'
  import Header from './components/Header.svelte'
  import Login from './components/Login.svelte'
  import PageBar from './components/PageBar.svelte'
  import { getDashboard, getState } from './lib/api'
  import { AUTH_REQUIRED_EVENT, SESSION_EXPIRED_EVENT, getMe, logout } from './lib/auth'
  import { mergeStates } from './lib/states'
  import { S } from './lib/strings'
  import { S4 } from './lib/strings_m4'
  import { connect } from './lib/stream'
  import type { Conn, Dashboard, Me, TileState } from './lib/types'

  const PAGE_KEY = 'ezdash.page'

  let dashboard = $state<Dashboard | null>(null)
  let states: Record<string, TileState> = $state({})
  let conn = $state<Conn>('connecting')
  let lastEvent = $state(0)
  let loadError = $state<string | null>(null)
  let me = $state<Me | null>(null)
  // Anonymous viewer chose "Anmelden": show the login view instead of the grid.
  let showLogin = $state(false)
  /** edit mode toggle (the editing UI is added in Task 9) */
  let editRequested = $state(false)
  // Editor UI only for editors, whatever the toggle says.
  const editing = $derived(editRequested && me?.role === 'editor')
  let authError = $state<string | null>(null)
  let sessionExpired = $state(false)
  let pageName = $state<string | null>(readPage())

  function readPage(): string | null {
    try {
      return localStorage.getItem(PAGE_KEY)
    } catch {
      return null
    }
  }

  function selectPage(i: number) {
    const p = dashboard?.pages[i]
    if (!p) return
    pageName = p.name
    try {
      localStorage.setItem(PAGE_KEY, p.name)
    } catch {
      /* private mode: remember for this session only */
    }
  }

  const pageIdx = $derived.by(() => {
    const i = dashboard?.pages.findIndex((p) => p.name === pageName) ?? -1
    return i >= 0 ? i : 0
  })
  const page = $derived(dashboard?.pages[pageIdx] ?? null)

  // States of the tiles that exist in the current dashboard (all pages).
  const dashboardStates = $derived.by(() => {
    if (!dashboard) return []
    const out: TileState[] = []
    for (const p of dashboard.pages)
      for (const g of p.groups)
        for (const t of g.tiles) {
          const s = states[t.id]
          if (s) out.push(s)
        }
    return out
  })

  // Every load gets a sequence number; only the newest load may apply its result.
  let loadSeq = 0

  async function loadMe() {
    try {
      me = await getMe()
    } catch {
      /* keep the previous state; the dashboard load reports the error */
    }
  }

  async function onAuthChange() {
    showLogin = false
    editRequested = false
    authError = null
    loadError = null
    lastEvent = 0
    loadSeq++ // drop results of loads started under the old session
    dashboard = null
    states = {}
    stopStream()
    await loadMe()
    if (me && me.role !== 'none') {
      startStream() // reconnect now instead of waiting for the backoff
      await load()
    }
  }

  async function doLogout() {
    try {
      await logout()
    } catch {
      authError = S4.logoutFailed
      return
    }
    await onAuthChange()
  }

  const needsLogin = $derived(me?.role === 'none' || showLogin)

  async function load() {
    const seq = ++loadSeq
    try {
      const [d, st] = await Promise.all([getDashboard(), getState()])
      if (seq !== loadSeq) return
      dashboard = d
      states = mergeStates(states, st)
      loadError = null
      if (st.length) lastEvent = Math.max(lastEvent, Date.now())
      if (d.title) document.title = d.title
    } catch (e) {
      if (seq !== loadSeq) return
      loadError = e instanceof Error ? e.message : String(e)
    }
  }

  let stopStreamFn: (() => void) | null = null

  function stopStream() {
    stopStreamFn?.()
    stopStreamFn = null
    conn = 'connecting'
  }

  function startStream() {
    stopStream()
    stopStreamFn = connect({
      onState(s) {
        states[s.id] = s
        lastEvent = Date.now()
      },
      onConfig() {
        void load()
      },
      onStatus(s) {
        conn = s
        if (s !== 'live') return
        // Initial loads failed (server down at start): retry once the stream is back.
        if (!me) void loadMe().then(() => {
          if (me && me.role !== 'none' && !dashboard) void load()
        })
        else if (!dashboard && me.role !== 'none') void load()
      },
    })
  }

  onMount(() => {
    void loadMe().then(() => {
      if (me?.role !== 'none') void load()
    })
    const onAuthRequired = () => void loadMe()
    window.addEventListener(AUTH_REQUIRED_EVENT, onAuthRequired)
    const onExpired = () => (sessionExpired = true)
    window.addEventListener(SESSION_EXPIRED_EVENT, onExpired)
    startStream()
    return () => {
      window.removeEventListener(SESSION_EXPIRED_EVENT, onExpired)
      stopStream()
      window.removeEventListener(AUTH_REQUIRED_EVENT, onAuthRequired)
    }
  })
</script>

<div class="app">
  <Header
    title={dashboard?.title || 'ezDash'}
    states={dashboardStates}
    {conn}
    {lastEvent}
    {me}
    {editing}
    oneditrequest={() => (editRequested = !editRequested)}
    onlogin={() => (showLogin = true)}
    onlogout={doLogout}
  />
  {#if sessionExpired}
    <div class="autherr expired" role="alert">
      <span>{S4.sessionExpired}</span>
      <button type="button" onclick={() => location.reload()}>{S4.reload}</button>
    </div>
  {/if}
  {#if authError}<p class="autherr" role="alert">{authError}</p>{/if}
  {#if needsLogin && me}
    <Login
      loginEnabled={me.loginEnabled}
      onsuccess={onAuthChange}
      onback={me.role !== 'none' ? () => (showLogin = false) : undefined}
    />
  {:else}
  <Banner
    noAuth={dashboard?.noAuth ?? false}
    noAuthAcknowledged={dashboard?.noAuthAcknowledged ?? false}
    configError={dashboard?.configError ?? null}
    {loadError}
  />
  {#if dashboard && dashboard.pages.length > 1}
    <PageBar pages={dashboard.pages} active={pageIdx} onselect={selectPage} />
  {/if}
  {#if page}
    {#key pageIdx}
      <Grid {page} {states} />
    {/key}
  {:else if !dashboard && !loadError}
    <p class="muted">{S.loading}</p>
  {/if}
  {/if}
</div>

<style>
  .app {
    max-width: 1680px;
    margin: 0 auto;
  }
  .autherr {
    color: var(--ez-bad);
    font-size: 12px;
    margin: 0 0 var(--ez-gap);
  }
  .expired {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .expired button {
    font: inherit;
    font-size: 12px;
    color: var(--ez-text);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 28px;
    padding: 0 10px;
    cursor: pointer;
  }
  .muted {
    color: var(--ez-muted);
  }
</style>
