<script lang="ts">
  import { onMount, tick } from 'svelte'
  import Banner from './components/Banner.svelte'
  import Grid from './components/Grid.svelte'
  import Header from './components/Header.svelte'
  import ProblemList from './components/ProblemList.svelte'
  import Login from './components/Login.svelte'
  import PageBar from './components/PageBar.svelte'
  import SearchBox from './components/SearchBox.svelte'
  import SearchResults from './components/SearchResults.svelte'
  import TileDetail from './components/TileDetail.svelte'
  import EditBar from './components/edit/EditBar.svelte'
  import TileEditor from './components/edit/TileEditor.svelte'
  import SourcesEditor from './components/edit/SourcesEditor.svelte'
  import FileEditor from './components/edit/FileEditor.svelte'
  import HistoryPanel from './components/edit/HistoryPanel.svelte'
  import Catalog from './components/edit/Catalog.svelte'
  import KioskTokens from './components/edit/KioskTokens.svelte'
  import DiscoveryPanel from './components/edit/DiscoveryPanel.svelte'
  import ConflictDialog from './components/edit/ConflictDialog.svelte'
  import { closeConflict, closePanel, confirmDone, openPanel, panels, resetPanels, showConflict, type Panel } from './lib/editpanels.svelte'
  import { getDashboard, getState } from './lib/api'
  import { AUTH_REQUIRED_EVENT, SESSION_EXPIRED_EVENT, getMe, logout } from './lib/auth'
  import { needsLoad, offline } from './lib/offline.svelte'
  import { mergeStates } from './lib/states'
  import { S } from './lib/strings'
  import { S4 } from './lib/strings_m4'
  import { DEFAULT_SEARCH_URL, isSlashShortcut, searchAction, searchTiles, webQuery, webSearchURL } from './lib/search'
  import { connect } from './lib/stream'
  import { reloadTheme } from './lib/theme'
  import { SD, getDiscovery, pinPayload, pinTarget, type DiscoveredTileDef } from './lib/discovery'
  import {
    ConflictError,
    appendTile,
    canOpenTile,
    fileOfError,
    getFile,
    getSchema,
    getTile,
    moveTile,
    previewDashboard,
    putTile,
    type EditorSchema,
    type Pos,
    type TileObj,
  } from './lib/editor'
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
  /** edit mode toggle */
  let editRequested = $state(false)
  // Editor UI only for editors, whatever the toggle says.
  const editing = $derived(editRequested && me?.role === 'editor')
  let editSchema = $state<EditorSchema | null>(null)
  /** open tile editor: a tile id, or a new tile at pos */
  let editTarget = $state<{ id: string } | { pos: Pos } | null>(null)
  /** bumped to remount the tile editor (reload its data) */
  let editorKey = $state(0)
  /** dashboard with unsaved edits applied (preview) */
  let preview = $state<Dashboard | null>(null)
  let editError = $state<string | null>(null)
  let authError = $state<string | null>(null)
  let sessionExpired = $state(false)
  let pageName = $state<string | null>(readPage())
  /** tile shown in the detail view (view mode only) */
  let detailId = $state<string | null>(null)

  /** search box open; the text shows results instead of the page */
  let searchOpen = $state(false)
  let query = $state('')
  let searchBox = $state<{ focus: () => void } | null>(null)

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
    problemsOpen = false // a page tab leaves the problem list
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
  const shown = $derived(preview ?? dashboard)
  const page = $derived(shown?.pages[pageIdx] ?? null)

  // Detail view: the tile of the shown page; gone (config change) or edit mode closes it.
  // Any page of the dashboard: search results link to tiles of other pages.
  const detailTile = $derived.by(() => {
    if (!detailId || editing || !shown) return null
    for (const p of shown.pages) for (const g of p.groups) for (const t of g.tiles) if (t.id === detailId) return t
    return null
  })
  $effect(() => {
    if (detailId && !detailTile) detailId = null
  })

  // Search is a view-mode feature: editing closes it.
  const searching = $derived(searchOpen && !editing && query.trim() !== '')
  const hits = $derived(dashboard && searching && !query.trim().startsWith('?') ? searchTiles(dashboard, query) : [])

  function closeSearch() {
    const hadFocus = !!document.activeElement?.closest('.ez-search')
    searchOpen = false
    query = ''
    // Esc/close: hand focus back to the header button that opened the search.
    if (hadFocus) void tick().then(() => document.querySelector<HTMLElement>('.ez-header .search')?.focus())
  }
  $effect(() => {
    if (editing && searchOpen) closeSearch()
  })

  /** Enter: first hit opens its detail view; no hit or "?" prefix = web search. */
  function submitSearch() {
    const a = searchAction(query, hits.length)
    if (a === 'first') detailId = hits[0].tile.id
    else if (a === 'web')
      window.open(webSearchURL(dashboard?.search.url || DEFAULT_SEARCH_URL, webQuery(query)), '_blank', 'noopener')
  }

  function onGlobalKey(e: KeyboardEvent) {
    // Esc closes the problem list (the detail view handles its own Esc first).
    if (e.key === 'Escape' && showProblems && !detailId && !e.defaultPrevented) {
      problemsOpen = false
      return
    }
    // Not while a sheet, dialog or the detail view is open, or on the login view.
    if (e.repeat || e.isComposing || e.defaultPrevented || !isSlashShortcut(e) || editing || sheetOpen || detailId || panels.conflict || needsLogin || !dashboard) return
    e.preventDefault()
    if (searchOpen) searchBox?.focus()
    else searchOpen = true
  }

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
    resetPanels()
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
      const redirect = await logout()
      if (redirect) {
        location.assign(redirect) // end the session at the identity provider too
        return
      }
    } catch {
      authError = S4.logoutFailed
      return
    }
    await onAuthChange()
  }

  const needsLogin = $derived(me?.role === 'none' || showLogin)

  // Problem list (header summary): view mode only, the search replaces it.
  let problemsOpen = $state(false)
  const showProblems = $derived(problemsOpen && !editing && !searchOpen && !needsLogin && !!dashboard)
  $effect(() => {
    if (problemsOpen && (editing || searchOpen)) problemsOpen = false
  })
  function toggleProblems() {
    problemsOpen = !problemsOpen
    if (problemsOpen) window.scrollTo({ top: 0 })
  }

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

  // "live" arrives with every state event: one load at a time is enough.
  let liveLoad = false
  function loadOnLive() {
    if (liveLoad) return
    liveLoad = true
    void load().finally(() => (liveLoad = false))
  }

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
        reloadTheme()
        void load()
      },
      onResume() {
        if (me?.role !== 'none') void load() // a view left in the background is stale
      },
      onStatus(s) {
        conn = s
        if (s !== 'live') return
        // Initial loads failed (server down at start): retry once the stream is back.
        // Also reload a view from the offline cache: connectivity may return without
        // an `online` event (VPN up, server restart).
        if (!me) void loadMe().then(() => {
          if (me && me.role !== 'none' && needsLoad(!!dashboard)) loadOnLive()
        })
        else if (me.role !== 'none' && needsLoad(!!dashboard)) loadOnLive()
      },
    })
  }

  // ---- edit mode ----

  $effect(() => {
    if (!editing) {
      editTarget = null
      preview = null
      editError = null
      resetPanels()
      return
    }
    if (!editSchema)
      getSchema().then(
        (s) => (editSchema = s),
        (e) => {
          editTarget = null // no editor without a schema: never leave the tiles locked
          editError = e instanceof Error && e.message ? e.message : S4.loadFailed
        },
      )
  })

  function closeEditor() {
    editTarget = null
    preview = null
  }

  async function afterWrite() {
    closeEditor()
    await load() // the server reloads too and sends SSE "config"
  }

  /** The single conflict hook: diff dialog (base: content the write was based on). */
  function onConflict(e: ConflictError, base?: string) {
    showConflict(e, base)
  }

  /** Conflict "Neu laden": drop own changes, reload the open editor and the dashboard. */
  async function reloadEditor() {
    const f = panels.conflict?.err.file
    if (f) panels.file = f // a reopened files/history panel shows the conflicting file
    closeConflict()
    editError = null
    preview = null
    editorKey++
    await load()
  }

  function writeError(e: unknown) {
    if (e instanceof ConflictError) onConflict(e)
    else editError = e instanceof Error && e.message ? e.message : S4.writeFailed
  }

  /** a sheet (tile editor or panel) is open: no other may open */
  const sheetOpen = $derived(!!editTarget || !!panels.open)
  /** config invalid and nothing to show: editors may fix the files directly */
  const degradedEditor = $derived(me?.role === 'editor' && !!dashboard?.configError && dashboard.pages.length === 0)

  /** a Pin write is running */
  let pinning = $state(false)

  /**
   * Pin: copies a discovered tile into dashboard.yaml at the end of the group
   * it is shown in (page and group are created there if needed); the same id
   * then makes dashboard.yaml win. tile: known by the Discovery panel,
   * else read from the editor API.
   */
  async function pinTile(id: string, tile?: DiscoveredTileDef) {
    if (pinning || !dashboard) return
    editError = null
    pinning = true
    try {
      const def = tile ?? (await getDiscovery()).objects.find((o) => o.id === id && o.tile)?.tile
      const at = pinTarget(dashboard.pages, id)
      if (!def || !at) {
        editError = SD.pinGone
        return
      }
      const { version } = await getFile('dashboard.yaml')
      await appendTile(at, pinPayload(def), version)
      await load()
    } catch (e) {
      if (e instanceof ConflictError) onConflict(e)
      else editError = e instanceof Error && e.message ? e.message : SD.pinFailed
    } finally {
      pinning = false
    }
  }

  function showPanel(p: Panel) {
    editError = null
    openPanel(p)
  }

  function addTile() {
    editError = null
    if (!editSchema) {
      editError = S4.loadFailed
      return
    }
    if (!page || page.groups.length === 0) {
      editError = S4.noGroup
      return
    }
    editTarget = { pos: { page: pageIdx, group: 0, index: -1 } }
  }

  async function moveTo(id: string, _from: Pos, to: Pos) {
    editError = null
    try {
      const doc = await getTile(id)
      await moveTile(id, to, doc.version)
      await load()
    } catch (e) {
      writeError(e)
    }
  }

  async function resizeTo(id: string, w: number, h: number) {
    editError = null
    if (dashboard) preview = previewDashboard(dashboard, id, { size: `${w}x${h}` })
    try {
      const doc = await getTile(id)
      await putTile(id, { ...doc.tile, size: `${w}x${h}` }, doc.version)
      await load()
    } catch (e) {
      writeError(e)
    } finally {
      if (!editTarget) preview = null
    }
  }

  function onPreview(t: TileObj, pos: Pos | null) {
    if (!dashboard || !editTarget) return
    preview = previewDashboard(dashboard, 'id' in editTarget ? editTarget.id : null, t, pos ?? undefined)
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

<svelte:window onkeydown={onGlobalKey} />

<div class="app ez-app" class:sheet={editing && !!editTarget && !!editSchema}>
  <Header
    title={dashboard?.title || 'ezDash'}
    states={dashboardStates}
    {conn}
    {lastEvent}
    offline={offline.value}
    {me}
    {editing}
    oneditrequest={() => (editRequested = !editRequested)}
    onlogin={() => (showLogin = true)}
    onlogout={doLogout}
    onsearch={dashboard && !editing && !needsLogin
      ? () => (searchOpen ? searchBox?.focus() : (searchOpen = true))
      : undefined}
    onproblems={dashboard && !editing && !needsLogin ? toggleProblems : undefined}
    problemsOpen={showProblems}
  >
    {#snippet nav()}
      {#if dashboard && dashboard.pages.length > 1 && !(needsLogin && me)}
        <PageBar pages={dashboard.pages} active={pageIdx} onselect={selectPage} />
      {/if}
    {/snippet}
  </Header>
  {#if sessionExpired}
    <div class="autherr expired" role="alert">
      <span>{S4.sessionExpired}</span>
      <button type="button" onclick={() => location.reload()}>{S4.reload}</button>
    </div>
  {/if}
  {#if authError}<p class="autherr" role="alert">{authError}</p>{/if}
  {#if editing && !needsLogin}
    <EditBar
      locked={sheetOpen}
      onadd={addTile}
      onsources={editSchema ? () => showPanel('sources') : undefined}
      onfiles={() => showPanel('files')}
      onhistory={() => showPanel('history')}
      onkiosk={me?.role === 'editor' ? () => showPanel('kiosk') : undefined}
      oncatalog={me?.role === 'editor' ? () => showPanel('catalog') : undefined}
      ondiscovery={me?.role === 'editor' ? () => showPanel('discovery') : undefined}
      ondone={() => {
        if (confirmDone()) editRequested = false
      }}
    />
    {#if editError}<p class="autherr" role="alert">{editError}</p>{/if}
  {/if}
  {#if needsLogin && me}
    <Login
      loginEnabled={me.loginEnabled}
      oidcEnabled={me.oidcEnabled ?? false}
      oidcLabel={me.oidcLabel ?? ''}
      onsuccess={onAuthChange}
      onback={me.role !== 'none' ? () => (showLogin = false) : undefined}
    />
  {:else}
  <Banner
    noAuth={dashboard?.noAuth ?? false}
    noAuthAcknowledged={dashboard?.noAuthAcknowledged ?? false}
    configError={dashboard?.configError ?? null}
    themeError={dashboard?.themeError ?? null}
    hasValidConfig={(dashboard?.pages.length ?? 0) > 0}
    {loadError}
    onedit={degradedEditor && !panels.open ? () => openPanel('files', fileOfError(dashboard?.configError)) : undefined}
  />
  {#if searchOpen && !editing}
    <SearchBox bind:this={searchBox} bind:query onsubmit={submitSearch} onclose={closeSearch} />
  {/if}
  {#if searching && dashboard}
    <SearchResults {query} {hits} {states} ondetail={(id) => (detailId = id)} />
  {/if}
  {#if showProblems && dashboard}
    <ProblemList {dashboard} {states} ondetail={(id) => (detailId = id)} onclose={() => (problemsOpen = false)} />
  {/if}
  {#if page}
    {#key pageIdx}
      {#if !searching && !showProblems}<Grid
        {page}
        {states}
        {editing}
        pageIndex={pageIdx}
        locked={sheetOpen}
        onopen={(id) => {
          if (!editSchema || !canOpenTile(id, sheetOpen)) return
          editError = null
          preview = null
          editTarget = { id }
        }}
        onmove={moveTo}
        onresize={resizeTo}
        onpin={me?.role === 'editor' ? (id) => void pinTile(id) : undefined}
        {pinning}
        ondetail={(id) => (detailId = id)}
      />{/if}
    {/key}
    {#if detailTile}
      {#key `${detailTile.id}|${detailTile.widget}|${detailTile.sparkline}|${detailTile.series.length}`}
        <TileDetail
          tile={detailTile}
          state={states[detailTile.id]}
          canTest={me?.role === 'editor'}
          onclose={() => (detailId = null)}
        />
      {/key}
    {/if}
  {:else if !dashboard && !loadError}
    <p class="muted">{S.loading}</p>
  {/if}
  {/if}
  {#if editing && editSchema && editTarget}
    {#key `${editorKey}|${'id' in editTarget ? editTarget.id : 'new'}`}
      <TileEditor
        schema={editSchema}
        id={'id' in editTarget ? editTarget.id : null}
        newPos={'pos' in editTarget ? editTarget.pos : undefined}
        groups={page?.groups.map((g) => g.name) ?? []}
        onpreview={onPreview}
        onwritten={afterWrite}
        onclose={closeEditor}
        onconflict={onConflict}
      />
    {/key}
  {/if}
  {#key editorKey}
    {#if panels.open === 'sources' && editing && editSchema}
      <SourcesEditor schema={editSchema} onwritten={load} onclose={closePanel} onconflict={onConflict} />
    {:else if panels.open === 'files' && me?.role === 'editor'}
      <FileEditor file={panels.file} onwritten={load} onclose={closePanel} onconflict={onConflict} />
    {:else if panels.open === 'history' && editing}
      <HistoryPanel file={panels.file} onwritten={load} onclose={closePanel} onconflict={onConflict} />
    {:else if panels.open === 'kiosk' && editing && me?.role === 'editor'}
      <KioskTokens kiosks={dashboard?.kiosks ?? {}} onclose={closePanel} />
    {:else if panels.open === 'catalog' && editing && me?.role === 'editor' && dashboard}
      <Catalog pages={dashboard.pages} {pageIdx} onwritten={load} onclose={closePanel} onconflict={onConflict} />
    {:else if panels.open === 'discovery' && editing && me?.role === 'editor'}
      <DiscoveryPanel {pinning} onpin={pinTile} onclose={closePanel} />
    {/if}
  {/key}
  {#if panels.conflict}
    <ConflictDialog err={panels.conflict.err} base={panels.conflict.base} onreload={reloadEditor} onclose={closeConflict} />
  {/if}
</div>

<style>
  .app {
    max-width: 1680px;
    margin: 0 auto;
  }
  /* keep the grid (preview) visible next to the tile editor sidebar */
  @media (min-width: 700px) {
    .app.sheet {
      padding-right: 420px;
    }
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
    padding: 0 var(--ez-space-2);
    cursor: pointer;
  }
  .muted {
    color: var(--ez-muted);
  }
  @media (pointer: coarse) {
    .expired button {
      min-height: 44px;
      min-width: 44px;
    }
  }
</style>
