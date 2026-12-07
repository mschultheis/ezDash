<script lang="ts">
  import { onMount } from 'svelte'
  import Banner from './components/Banner.svelte'
  import Grid from './components/Grid.svelte'
  import Header from './components/Header.svelte'
  import Login from './components/Login.svelte'
  import PageBar from './components/PageBar.svelte'
  import { getDashboard, getState } from './lib/api'
  import { AUTH_REQUIRED_EVENT, getMe, logout } from './lib/auth'
  import { mergeStates } from './lib/states'
  import { S } from './lib/strings'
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
  let editing = $state(false)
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
    editing = false
    dashboard = null
    states = {}
    await loadMe()
    if (me && me.role !== 'none') await load()
  }

  async function doLogout() {
    try {
      await logout()
    } catch {
      /* session may already be gone */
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

  onMount(() => {
    void loadMe().then(() => {
      if (me?.role !== 'none') void load()
    })
    const onAuthRequired = () => void loadMe()
    window.addEventListener(AUTH_REQUIRED_EVENT, onAuthRequired)
    const stop = connect({
      onState(s) {
        states[s.id] = s
        lastEvent = Date.now()
      },
      onConfig() {
        void load()
      },
      onStatus(s) {
        conn = s
        // The initial load failed (server down at start): retry once the stream is back.
        if (s === 'live' && !dashboard && me?.role !== 'none') void load()
      },
    })
    return () => {
      stop()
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
    oneditrequest={() => (editing = !editing)}
    onlogin={() => (showLogin = true)}
    onlogout={doLogout}
  />
  {#if needsLogin && me}
    <Login loginEnabled={me.loginEnabled} onsuccess={onAuthChange} />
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
  .muted {
    color: var(--ez-muted);
  }
</style>
