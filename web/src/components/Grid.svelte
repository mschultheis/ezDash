<script lang="ts">
  import Tile from './Tile.svelte'
  import EditOverlay from './edit/EditOverlay.svelte'
  import { NEW_TILE_ID, dropPos, snapSize, type Phase, type Pos } from '../lib/editor'
  import { useNow } from '../lib/reactive.svelte'
  import { COMPACT_MAX, mobileLayout } from '../lib/size'
  import type { Page, TileDef, TileState } from '../lib/types'

  interface Props {
    page: Page
    states: Record<string, TileState>
    /** edit mode: overlays with move/resize handles */
    editing?: boolean
    /** page index (edit positions) */
    pageIndex?: number
    /** drag and resize off (tile editor open) */
    locked?: boolean
    onopen?: (id: string) => void
    /** view mode: click/tap on a tile opens its detail view */
    ondetail?: (id: string) => void
    onmove?: (id: string, from: Pos, to: Pos) => void
    onresize?: (id: string, w: number, h: number) => void
    /** edit mode: pin a discovered tile into dashboard.yaml */
    onpin?: (id: string) => void
    /** a pin is running: Pin buttons disabled */
    pinning?: boolean
    /** render phone-hidden tiles normally (search results) */
    showHidden?: boolean
  }
  let {
    page,
    states,
    editing = false,
    pageIndex = 0,
    locked = false,
    onopen,
    ondetail,
    onmove,
    onresize,
    onpin,
    pinning = false,
    showHidden = false,
  }: Props = $props()

  // Stale ages ("vor X min") re-render every 15 s.
  const clock = useNow(15000)

  // Viewport width: phone layout (6 tracks, capped heights) up to COMPACT_MAX.
  let vw = $state(typeof window === 'undefined' ? 1024 : window.innerWidth)
  const phone = $derived(vw <= COMPACT_MAX)

  // Remount a tile when its graph-relevant config changes (range loader is per mount),
  // and when the phone layout switches (sparklines of one-row stats load only there).
  const key = (t: TileDef) =>
    `${t.id}|${t.widget}|${t.range}|${t.series.length}|${t.sparkline}|${t.w}|${t.h}|${phone}`

  // ---- edit mode: drag (move) ----
  let drag = $state<{ gi: number; ti: number; x: number; y: number; title: string } | null>(null)
  let drop = $state<{ gi: number; ti: number; after: boolean } | null>(null)
  let root = $state<HTMLElement | null>(null)

  function dropAt(x: number, y: number) {
    const el = document.elementFromPoint(x, y)
    if (!el || !root?.contains(el)) return null
    const tile = el.closest<HTMLElement>('[data-pos]')
    if (tile) {
      const [gi, ti] = tile.dataset.pos!.split(':').map(Number)
      const r = tile.getBoundingClientRect()
      // Diagonal split: upper-left half drops before, lower-right half after
      // (works for rows on desktop and stacked tiles on phones).
      const after = (x - r.left) / r.width + (y - r.top) / r.height > 1
      return { gi, ti, after }
    }
    const grid = el.closest<HTMLElement>('[data-group]')
    // A gap or hole between tiles is no target; an empty group is.
    if (grid && page.groups[Number(grid.dataset.group)]?.tiles.length === 0) {
      return { gi: Number(grid.dataset.group), ti: -1, after: true }
    }
    return null
  }

  function onDrag(gi: number, ti: number, t: TileDef, phase: Phase, x: number, y: number) {
    if (phase === 'move') {
      drag = { gi, ti, x, y, title: t.title }
      drop = dropAt(x, y)
      // Scroll while the pointer is near the top or bottom edge.
      if (y < 48) window.scrollBy(0, -16)
      else if (y > window.innerHeight - 48) window.scrollBy(0, 16)
      return
    }
    const d = phase === 'end' ? dropAt(x, y) : null
    drag = null
    drop = null
    if (!d) return
    const from = { page: pageIndex, group: gi, index: ti }
    const to = dropPos(from, d.gi, d.ti, d.after)
    if (to) onmove?.(t.id, from, to)
  }

  const dropSide = (gi: number, ti: number) =>
    drop && drag && drop.gi === gi && drop.ti === ti && !(drag.gi === gi && drag.ti === ti) ? (drop.after ? 'after' : 'before') : null

  // ---- edit mode: resize ----
  let sizing = $state<{ id: string; w: number; h: number } | null>(null)
  let metrics: { colW: number; rowH: number; gap: number; mobile: boolean } | null = null

  function measure(gi: number) {
    const grid = root?.querySelector<HTMLElement>(`[data-group="${gi}"]`)
    if (!grid) return null
    const cs = getComputedStyle(grid)
    const cols = cs.gridTemplateColumns.split(' ').filter(Boolean)
    const gap = parseFloat(cs.columnGap) || 0
    const colW = parseFloat(cols[0]) || (grid.clientWidth - gap * 7) / 8
    const rowH = parseFloat(cs.gridAutoRows) || 74
    // Desktop has 8 tracks, the phone grid 6: on phones only the height resizes.
    return { colW, rowH, gap, mobile: cols.length < 8 }
  }

  function onResize(gi: number, t: TileDef, phase: Phase, dx: number, dy: number) {
    if (phase === 'move') {
      if (!sizing) metrics = measure(gi)
      if (!metrics) return
      sizing = { id: t.id, ...snapSize(t.w, t.h, dx, dy, metrics) }
      return
    }
    const s = sizing
    sizing = null
    metrics = null
    if (phase === 'end' && s && (s.w !== t.w || s.h !== t.h)) onresize?.(t.id, s.w, s.h)
  }

  const shown = (t: TileDef): TileDef => (sizing && sizing.id === t.id ? { ...t, w: sizing.w, h: sizing.h } : t)
</script>

<svelte:window bind:innerWidth={vw} />

<div class="groups ez-group" bind:this={root}>
  {#each page.groups as g, gi (gi)}
    {#if g.showTitle && g.name}
      <h2 class="gh">{g.name}</h2>
    {/if}
    <div class="grid" class:empty={editing && g.tiles.length === 0} data-group={gi}>
      {#each g.tiles as t, ti (key(t))}
        {@const st = shown(t)}
        {@const ml0 = mobileLayout(st, vw)}
        {@const ml = showHidden && !editing ? { ...ml0, hide: false } : ml0}
        <!-- Hidden on phones: not rendered, except in edit mode (dimmed with a hint). -->
        {#if !(phone && ml.hide) || editing}
        <Tile
          tile={st}
          state={states[t.id]}
          now={clock.now}
          layout={ml}
          {phone}
          onopen={!editing && ondetail ? () => ondetail(t.id) : undefined}
          onpin={editing && t.discovered && onpin ? () => onpin(t.id) : undefined}
          pinDisabled={locked || pinning}
        >
          {#snippet overlay()}
            <!-- Discovered tiles cannot be edited, moved or resized in place (Pin instead). -->
            {#if editing && t.id !== NEW_TILE_ID && !t.discovered}
              <EditOverlay
                title={t.title}
                pos={`${gi}:${ti}`}
                dragging={!!drag && drag.gi === gi && drag.ti === ti}
                drop={dropSide(gi, ti)}
                {locked}
                onopen={() => onopen?.(t.id)}
                ondrag={(p, x, y) => onDrag(gi, ti, t, p, x, y)}
                onresize={(p, dx, dy) => onResize(gi, t, p, dx, dy)}
              />
            {/if}
          {/snippet}
        </Tile>
        {/if}
      {/each}
    </div>
  {/each}
  {#if drag}
    <div class="ghost" style:left="{drag.x}px" style:top="{drag.y}px" aria-hidden="true">{drag.title}</div>
  {/if}
</div>

<style>
  .grid {
    display: grid;
    grid-template-columns: repeat(8, minmax(0, 1fr));
    grid-auto-rows: var(--ez-row);
    grid-auto-flow: dense;
    gap: var(--ez-gap);
  }
  .grid.empty {
    min-height: var(--ez-row);
    border: 1px dashed var(--ez-line);
    border-radius: var(--ez-radius);
  }
  .grid + .grid,
  .grid + .gh {
    margin-top: var(--ez-gap);
  }
  .gh {
    font-size: 11px;
    font-weight: 500;
    color: var(--ez-muted);
    text-transform: uppercase;
    letter-spacing: 0.06em;
    margin: 4px 2px var(--ez-gap);
    display: flex;
    gap: 8px;
    align-items: center;
  }
  .gh::after {
    content: '';
    flex: 1;
    height: 1px;
    background: var(--ez-line);
  }
  .grid + .gh {
    margin-top: calc(var(--ez-gap) * 2);
  }
  .ghost {
    position: fixed;
    z-index: 20;
    transform: translate(12px, 12px);
    pointer-events: none;
    font-size: 12px;
    color: var(--ez-text);
    background: var(--ez-tile);
    border: 1px solid var(--ez-accent);
    border-radius: var(--ez-radius);
    padding: 4px var(--ez-space-2);
    max-width: 200px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  @media (max-width: 699.98px) {
    .grid {
      grid-template-columns: repeat(6, minmax(0, 1fr));
      grid-auto-rows: var(--ez-row-c);
      gap: var(--ez-gap-c);
    }
    .grid.empty {
      min-height: var(--ez-row-c);
    }
    .grid + .grid {
      margin-top: var(--ez-gap-c);
    }
    .grid + .gh {
      margin-top: calc(var(--ez-gap-c) * 2);
    }
  }
</style>
