<script module lang="ts">
  /** mounted dialogs that own a history entry; a remount (same flush) keeps the entry */
  let live = 0
</script>

<script lang="ts">
  // Detail view of one tile: a large graph with range picker and cursor values,
  // or the current values large. Centred dialog on desktop (max 960 px),
  // full screen with safe areas on phones. Closes on Esc, backdrop click, the
  // close button and the back gesture (own history entry, optional for kiosk).
  import { onMount } from 'svelte'
  import AreaChart from './blocks/AreaChart.svelte'
  import Stat from './blocks/Stat.svelte'
  import { seriesColor } from '../lib/chart'
  import { RANGES, apiRange, defaultRange, hasGraph, type DetailRange } from '../lib/detail'
  import { errorHint } from '../lib/errors'
  import { ApiError } from '../lib/auth'
  import { testErrorText } from '../lib/catalog'
  import { getTile, testTile, type TraceStep } from '../lib/editor'
  import TestReport from './edit/TestReport.svelte'
  import { SC } from '../lib/strings_catalog'
  import { formatValue } from '../lib/format'
  import { safeHref } from '../lib/href'
  import TileIcon from './TileIcon.svelte'
  import { useNow, useRange } from '../lib/reactive.svelte'
  import { chartModel } from '../lib/series'
  import { S, ago } from '../lib/strings'
  import { S4 } from '../lib/strings_m4'
  import { S5 } from '../lib/strings_m5'
  import type { Status, TileDef, TileState } from '../lib/types'

  interface Props {
    tile: TileDef
    state?: TileState
    onclose: () => void
    /** kiosk: close after this many ms without a touch in the dialog */
    autoClose?: number
    /** push a history entry so the back gesture closes (off in the kiosk) */
    useHistory?: boolean
    /** editors: show "Test connection" */
    canTest?: boolean
  }
  let { tile, state: st, onclose, autoClose, useHistory = true, canTest = false }: Props = $props()

  let testing = $state(false)
  let steps = $state<TraceStep[] | null>(null)
  let hints = $state<Record<string, string> | undefined>()
  let testError = $state<string | null>(null)

  /** Runs the queries of the tile as written in dashboard.yaml once. */
  async function test() {
    testing = true
    testError = null
    steps = null
    try {
      const r = await testTile((await getTile(tile.id)).tile)
      steps = r.steps
      hints = r.hints
    } catch (e) {
      // not in dashboard.yaml: a discovered tile
      testError = e instanceof ApiError && e.status === 404 ? SC.discovered : testErrorText(e, SC.testFailed)
    } finally {
      testing = false
    }
  }

  // The parent remounts the dialog per tile, so the graph decision is fixed.
  // svelte-ignore state_referenced_locally
  const graph = hasGraph(tile)
  // svelte-ignore state_referenced_locally
  let range = $state<DetailRange>(defaultRange(tile))
  // svelte-ignore state_referenced_locally
  const data = graph ? useRange(tile, () => st?.updated, () => apiRange(range)) : null

  /** bindings the range result belongs to (labels before the first load) */
  const bindings = $derived(
    tile.widget === 'timeseries' ? tile.series : tile.widget === 'stat' ? tile.values.slice(0, 1) : tile.values,
  )
  const model = $derived(chartModel(data?.data ?? null, bindings))
  const n = $derived(model.columns.length)
  const colors = $derived(Array.from({ length: n }, (_, i) => seriesColor(i)))
  const labels = $derived(model.columns.map((c) => c.label))
  const unit = $derived(model.columns[0]?.unit ?? bindings[0]?.unit ?? '')
  const format = (v: number | null, i: number) => {
    const f = formatValue(v, model.columns[i]?.unit ?? '', undefined)
    return f.unit ? `${f.text} ${f.unit}` : f.text
  }
  const chartMsg = $derived(data?.error ?? (data && !data.data ? S.loading : model.empty ? S.noData : null))

  const status: Status = $derived(st?.status ?? 'unknown')
  const link = $derived(safeHref(tile.href))
  const values = $derived(st?.values ?? [])
  const clock = useNow(15000)
  const errHint = $derived(st?.error ? errorHint(st) : '')
  const age = $derived(st && st.updated > 0 ? ago(clock.now - st.updated) : null)

  let closeBtn: HTMLButtonElement
  let dialogEl: HTMLDivElement

  // ---- focus trap: Tab stays inside the dialog ----
  function trap(e: KeyboardEvent) {
    if (e.key !== 'Tab') return
    const els = [
      ...dialogEl.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])'),
    ]
    if (!els.length) return
    const first = els[0]
    const last = els[els.length - 1]
    const a = document.activeElement
    if (e.shiftKey && (a === first || !dialogEl.contains(a))) {
      e.preventDefault()
      last.focus()
    } else if (!e.shiftKey && (a === last || !dialogEl.contains(a))) {
      e.preventDefault()
      first.focus()
    }
  }

  // ---- closing ----
  let done = false
  let pushed = false
  const ours = () => (history.state as { ezDetail?: string } | null)?.ezDetail === tile.id

  function close() {
    if (done) return
    done = true
    // Drop our history entry; its popstate then finds `done` set.
    if (pushed && ours()) history.back()
    onclose()
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      close()
    }
  }

  function onBackdrop(e: MouseEvent) {
    if (e.target === e.currentTarget) close()
  }

  // ---- kiosk: auto close, every touch in the dialog restarts the timer ----
  let timer: ReturnType<typeof setTimeout> | null = null
  function restart() {
    if (!autoClose) return
    if (timer) clearTimeout(timer)
    timer = setTimeout(close, autoClose)
  }

  onMount(() => {
    const before = document.activeElement as HTMLElement | null
    closeBtn?.focus()
    const html = document.documentElement
    const overflow = html.style.overflow
    html.style.overflow = 'hidden'

    const onPop = () => {
      if (done) return
      done = true
      onclose()
    }
    if (useHistory) {
      // Remount of the same tile (config reload): adopt the existing entry.
      if (!ours()) {
        const prev = typeof history.state === 'object' && history.state ? history.state : {}
        history.pushState({ ...prev, ezDetail: tile.id }, '')
      }
      pushed = true
      live++
      window.addEventListener('popstate', onPop)
    }
    restart()
    return () => {
      if (timer) clearTimeout(timer)
      window.removeEventListener('popstate', onPop)
      if (pushed) {
        live--
        // Unmounted by the parent (e.g. edit mode): drop our entry as well, unless
        // a remount in the same flush took it over.
        if (!done) queueMicrotask(() => live === 0 && ours() && history.back())
      }
      done = true
      html.style.overflow = overflow
      before?.focus?.()
    }
  })
</script>

<svelte:window onkeydown={onKey} />

<!-- Esc closes; the backdrop click is a pointer shortcut only. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="backdrop" onclick={onBackdrop}>
  <div
    class="dialog ez-detail"
    role="dialog"
    aria-modal="true"
    aria-label={S5.detail(tile.title)}
    tabindex="-1"
    onpointerdown={restart}
    onkeydown={(e) => {
      restart()
      trap(e)
    }}
    bind:this={dialogEl}
    onwheel={restart}
  >
    <header>
      <TileIcon icon={tile.icon} title={tile.title} color={tile.icon_color} size={24} />
      <h2>{tile.title}</h2>
      {#if link}
        <a class="btn open" href={link} target="_blank" rel="noopener">{S5.open}</a>
      {/if}
      {#if canTest && tile.widget !== 'link'}
        <button type="button" class="btn" disabled={testing} onclick={test}>{testing ? SC.testing : SC.report.button}</button>
      {/if}
      <button type="button" class="btn x" aria-label={S4.close} bind:this={closeBtn} onclick={close}>×</button>
    </header>

    <div class="body">
      {#if tile.description}
        <p class="muted desc">{tile.description}</p>
      {/if}
      {#if tile.widget !== 'link' || tile.check}
        <p class="status">
          <span class="dot {status}" aria-hidden="true"></span>
          <span>{S.status[status]}</span>
          {#if age}<span class="muted">· {S5.updated} {age}</span>{/if}
          {#if st?.check && !st.check.status}
            <span class="muted">· {S5.latency} {Math.round(st.check.latencyMs)} ms</span>
          {/if}
        </p>
        {#if st?.error}<p class="err" role="alert">{st.error}</p>{/if}
        {#if errHint}<p class="muted">{errHint}</p>{/if}
        {#if st?.message}<p class="muted">{st.message}</p>{/if}
        {#if st?.check?.detail}<p class="muted">{st.check.detail}</p>{/if}
      {/if}

      {#if testError}<p class="err" role="alert">{testError}</p>{/if}
      {#if steps}<TestReport {steps} {hints} />{/if}

      {#if graph}
        <div class="ranges" role="group" aria-label={S5.range}>
          {#each RANGES as r (r)}
            <button type="button" class="btn rng" aria-pressed={range === r} onclick={() => (range = r)}>
              {S5.ranges[r]}
            </button>
          {/each}
        </div>
        <div class="chart">
          <AreaChart data={model.data} {labels} {colors} {unit} {format} cursor height="min(50dvh, 420px)" />
          {#if chartMsg}<div class="msg" role="status">{chartMsg}</div>{/if}
        </div>
        <div class="legend">
          {#each model.columns as c, i (i)}
            <Stat label={c.label} value={c.last} unit={c.unit} variant="big" swatch={colors[i]} />
          {/each}
        </div>
      {:else if values.length}
        <div class="values">
          {#each values as v, i (i)}
            <Stat
              label={v.label}
              value={v.value}
              unit={v.unit}
              decimals={v.decimals}
              status={v.status}
              text={v.text}
              variant="big"
            />
          {/each}
        </div>
      {/if}
    </div>
  </div>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 40;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: var(--ez-space-5);
    background: color-mix(in srgb, var(--ez-page) 70%, transparent);
    overscroll-behavior: contain;
  }
  .dialog {
    width: 100%;
    max-width: 960px;
    max-height: calc(100dvh - 2 * var(--ez-space-5));
    display: flex;
    flex-direction: column;
    background: var(--ez-tile);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    color: var(--ez-text);
    outline: none;
  }
  header {
    display: flex;
    align-items: center;
    gap: var(--ez-space-2);
    padding: var(--ez-space-3) var(--ez-space-4);
    border-bottom: 1px solid var(--ez-line);
  }
  h2 {
    margin: 0;
    flex: 1 1 auto;
    min-width: 0;
    font-size: 15px;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .btn {
    font: inherit;
    color: var(--ez-text);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 32px;
    min-width: 32px;
    padding: 0 var(--ez-space-2);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    text-decoration: none;
    flex: none;
  }
  .x {
    width: 44px;
    height: 44px;
    padding: 0;
    font-size: 20px;
    line-height: 1;
  }
  .body {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: var(--ez-space-4);
    display: flex;
    flex-direction: column;
    gap: var(--ez-space-3);
  }
  p {
    margin: 0;
  }
  .status {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--ez-space-2);
  }
  .muted {
    color: var(--ez-muted);
  }
  .desc {
    margin: 0 0 var(--ez-space-2);
    overflow-wrap: anywhere;
  }
  .err {
    color: var(--ez-bad);
    overflow-wrap: anywhere;
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ez-muted);
    opacity: 0.5;
  }
  .dot.ok {
    background: var(--ez-ok);
    opacity: 1;
  }
  .dot.warn {
    background: var(--ez-warn);
    opacity: 1;
  }
  .dot.error {
    background: var(--ez-bad);
    opacity: 1;
  }
  .ranges {
    display: flex;
    flex-wrap: wrap;
    gap: var(--ez-space-1);
  }
  .rng[aria-pressed='true'] {
    border-color: var(--ez-accent);
    color: var(--ez-accent);
  }
  .chart {
    position: relative;
    display: flex;
    flex-direction: column;
  }
  .msg {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--ez-muted);
    pointer-events: none;
  }
  .legend,
  .values {
    display: flex;
    flex-wrap: wrap;
    gap: var(--ez-space-3) var(--ez-space-5);
  }
  @media (hover: hover) {
    .btn:hover {
      border-color: var(--ez-muted);
    }
  }
  @media (pointer: coarse) {
    .btn {
      min-height: 44px;
      min-width: 44px;
    }
  }
  /* phones: full screen, clear of notch and home indicator */
  @media (max-width: 699.98px) {
    .backdrop {
      padding: 0;
      align-items: stretch;
    }
    .dialog {
      max-width: none;
      max-height: none;
      height: 100dvh;
      border: 0;
      border-radius: 0;
      padding: env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom)
        env(safe-area-inset-left);
    }
    header {
      padding: var(--ez-space-2) var(--ez-space-3);
    }
    .body {
      padding: var(--ez-space-3);
    }
  }
</style>
