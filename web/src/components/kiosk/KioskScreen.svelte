<script lang="ts">
  // One kiosk screen: 8 columns × rows equal rows filling the space below the
  // status bar; every tile at the explicit position from paginate().
  import Tile from '../Tile.svelte'
  import { KIOSK_COLS, type Placed } from '../../lib/kiosk'
  import { useNow } from '../../lib/reactive.svelte'
  import type { TileDef, TileState } from '../../lib/types'

  interface Props {
    screen: Placed[]
    rows: number
    states: Record<string, TileState>
  }
  let { screen, rows, states }: Props = $props()

  // Stale ages re-render every 15 s.
  const clock = useNow(15000)

  // Remount a tile when its graph-relevant config or its size changes (as in Grid).
  const key = (p: Placed, t: TileDef = p.tile) => `${t.id}|${t.widget}|${t.range}|${t.series.length}|${t.sparkline}|${p.w}|${p.h}`

  // Widgets size themselves from tile.w/h: hand them the clamped size (stable objects).
  const shown = $derived(screen.map((p) => (p.w === p.tile.w && p.h === p.tile.h ? p.tile : { ...p.tile, w: p.w, h: p.h })))
</script>

<div class="screen" style:--cols={KIOSK_COLS} style:--rows={rows}>
  {#each screen as p, i (key(p))}
    <div
      class="cell"
      data-tile={p.tile.id}
      style:grid-column="{p.col} / span {p.w}"
      style:grid-row="{p.row} / span {p.h}"
    >
      <Tile tile={shown[i]} state={states[p.tile.id]} now={clock.now} variant="kiosk" />
    </div>
  {/each}
</div>

<style>
  .screen {
    flex: 1 1 auto;
    min-height: 0;
    display: grid;
    grid-template-columns: repeat(var(--cols), minmax(0, 1fr));
    grid-template-rows: repeat(var(--rows), minmax(0, 1fr));
    gap: var(--ez-gap);
    padding: var(--ez-gap);
    box-sizing: border-box;
    overflow: hidden;
  }
  .cell {
    min-width: 0;
    min-height: 0;
    display: flex;
  }
  /* No navigation away from the wall display: links and buttons are inert. */
  .cell :global(a),
  .cell :global(button) {
    pointer-events: none;
  }
</style>
