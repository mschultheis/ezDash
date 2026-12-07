<script lang="ts">
  import Tile from './Tile.svelte'
  import { useNow } from '../lib/reactive.svelte'
  import type { Page, TileDef, TileState } from '../lib/types'

  interface Props {
    page: Page
    states: Record<string, TileState>
  }
  let { page, states }: Props = $props()

  // Stale ages ("vor X min") re-render every 15 s.
  const clock = useNow(15000)

  // Remount a tile when its graph-relevant config changes (range loader is per mount).
  const key = (t: TileDef) => `${t.id}|${t.widget}|${t.range}|${t.series.length}|${t.sparkline}`
</script>

{#each page.groups as g, gi (gi)}
  {#if g.showTitle && g.name}
    <h2 class="gh">{g.name}</h2>
  {/if}
  <div class="grid">
    {#each g.tiles as t (key(t))}
      <Tile tile={t} state={states[t.id]} now={clock.now} />
    {/each}
  </div>
{/each}

<style>
  .grid {
    display: grid;
    grid-template-columns: repeat(8, minmax(0, 1fr));
    grid-auto-rows: var(--ez-row);
    grid-auto-flow: dense;
    gap: var(--ez-gap);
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
  @media (max-width: 699.98px) {
    .grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
