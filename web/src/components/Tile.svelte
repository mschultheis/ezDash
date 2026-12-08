<script lang="ts">
  import type { Snippet } from 'svelte'
  import TileHeader from './TileHeader.svelte'
  import LinkWidget from './widgets/LinkWidget.svelte'
  import StatusWidget from './widgets/StatusWidget.svelte'
  import ListWidget from './widgets/ListWidget.svelte'
  import StatWidget from './widgets/StatWidget.svelte'
  import TimeseriesWidget from './widgets/TimeseriesWidget.svelte'
  import { mobileSpan } from '../lib/size'
  import { ago, S } from '../lib/strings'
  import type { TileDef, TileState } from '../lib/types'

  interface Props {
    tile: TileDef
    state?: TileState
    /** current time, ticking every 15 s (for the stale age) */
    now: number
    /** edit-mode layer over the tile */
    overlay?: Snippet
  }
  let { tile, state, now, overlay }: Props = $props()

  const stale = $derived(!!state?.stale)
  const age = $derived(stale && state && state.updated > 0 ? ago(now - state.updated) : undefined)
</script>

<section
  class="tile ez-tile"
  class:stale
  aria-label={tile.title}
  style:--w={tile.w}
  style:--h={tile.h}
  style:--mw={mobileSpan(tile.w)}
>
  <TileHeader
    title={tile.title}
    icon={tile.icon}
    href={tile.href}
    status={state?.status ?? 'unknown'}
    {age}
    error={state?.error}
    message={state?.message}
    showDot={tile.widget !== 'link'}
  />
  <div class="body ez-tile-body">
    {#if tile.widget === 'stat'}
      <StatWidget {tile} {state} />
    {:else if tile.widget === 'timeseries'}
      <TimeseriesWidget {tile} {state} />
    {:else if tile.widget === 'status'}
      <StatusWidget {tile} {state} />
    {:else if tile.widget === 'list'}
      <ListWidget {tile} {state} />
    {:else if tile.widget === 'link'}
      <LinkWidget {tile} />
    {:else}
      <span class="muted">{S.unknownWidget(tile.widget)}</span>
    {/if}
  </div>
  {@render overlay?.()}
</section>

<style>
  .tile {
    grid-column: span var(--w);
    grid-row: span var(--h);
    background: var(--ez-tile);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: var(--ez-pad-y) var(--ez-pad-x);
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    position: relative;
  }
  .body {
    flex: 1 1 auto;
    min-height: 0;
    display: flex;
    flex-direction: column;
    transition: opacity 0.3s ease;
  }
  .body > :global(*) {
    flex: 1 1 auto;
    min-height: 0;
  }
  .stale .body {
    opacity: 0.5;
  }
  .muted {
    color: var(--ez-muted);
  }
  @media (max-width: 699.98px) {
    .tile {
      grid-column: span var(--mw);
      padding: var(--ez-pad-y-c) var(--ez-pad-x-c);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .body {
      transition: none;
    }
  }
</style>
