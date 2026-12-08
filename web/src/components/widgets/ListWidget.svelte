<script lang="ts">
  import Sparkline from '../blocks/Sparkline.svelte'
  import { seriesColor } from '../../lib/chart'
  import { cssVar } from '../../lib/color'
  import { formatValue } from '../../lib/format'
  import { listRows, ROW_HEIGHT, visibleRows } from '../../lib/list'
  import { useRange } from '../../lib/reactive.svelte'
  import { S } from '../../lib/strings'
  import type { Status, TileDef, TileState } from '../../lib/types'

  interface Props {
    tile: TileDef
    state?: TileState
  }
  let { tile, state }: Props = $props()

  const showSpark = $derived(tile.sparkline && tile.w >= 3)
  // tile.sparkline/tile.w come from config and cannot change while the tile is mounted, so mounting useRange once is fine.
  // svelte-ignore state_referenced_locally
  const range = tile.sparkline && tile.w >= 3 ? useRange(tile, () => state?.updated) : null

  const rows = $derived(listRows(tile, state, range?.data ?? null))
  const vis = $derived(visibleRows(tile.h, rows.length))
  const shown = $derived(rows.slice(0, vis.shown))
  const hidden = $derived(vis.hidden)

  const dot: Record<Status, string> = {
    ok: '--ez-ok',
    warn: '--ez-warn',
    error: '--ez-bad',
    unknown: '--ez-muted',
  }
  const sparkColor = (s: Status) =>
    s === 'warn' ? cssVar('--ez-warn') : s === 'error' ? cssVar('--ez-bad') : seriesColor(0)
  const fmt = (v: number | null, unit: string, d?: number) => {
    const f = formatValue(v, unit, d)
    return f.unit ? `${f.text} ${f.unit}` : f.text
  }
</script>

<ul class="list ez-list" style:--rh="{ROW_HEIGHT}px">
  {#each shown as r, i (i)}
    <li class="row">
      <i
        class="dot"
        style:background="var({dot[r.status]})"
        role="img"
        aria-label={S.status[r.status]}
        title={S.status[r.status]}
      ></i>
      <span class="nm" title={r.label}>{r.label}</span>
      {#if showSpark && r.spark}
        <span class="sp"><Sparkline data={r.spark} color={sparkColor(r.status)} /></span>
      {:else if showSpark}
        <span class="sp"></span>
      {/if}
      <span class="v" class:warn={r.status === 'warn'} class:bad={r.status === 'error'}>
        {r.value == null && r.text ? r.text : fmt(r.value, r.unit, r.decimals)}
      </span>
    </li>
  {/each}
  {#if hidden > 0}
    <li class="more">{S.moreRows(hidden)}</li>
  {/if}
</ul>

<style>
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    overflow: hidden;
  }
  .row,
  .more {
    display: flex;
    align-items: center;
    gap: 8px;
    height: var(--rh);
    min-width: 0;
  }
  .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    flex: none;
  }
  .nm {
    flex: 1 1 0;
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sp {
    flex: none;
    width: 56px;
    height: 16px;
    display: flex;
  }
  .v {
    flex: none;
    max-width: 50%;
    text-align: right;
    font-variant-numeric: tabular-nums;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .v.warn {
    color: var(--ez-warn);
  }
  .v.bad {
    color: var(--ez-bad);
  }
  .more {
    color: var(--ez-muted);
    font-size: 11px;
  }
</style>
