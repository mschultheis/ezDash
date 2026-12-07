<script lang="ts">
  import { S } from '../lib/strings'
  import type { Page } from '../lib/types'

  interface Props {
    pages: Page[]
    active: number
    onselect: (i: number) => void
  }
  let { pages, active, onselect }: Props = $props()
</script>

<nav class="pages" aria-label={S.pages}>
  {#each pages as p, i (i)}
    <button
      type="button"
      class="chip"
      class:on={i === active}
      aria-current={i === active ? 'page' : undefined}
      onclick={() => onselect(i)}>{p.name}</button
    >
  {/each}
</nav>

<style>
  .pages {
    display: flex;
    gap: 6px;
    overflow-x: auto;
    scroll-snap-type: x proximity;
    -webkit-overflow-scrolling: touch;
    scrollbar-width: none;
    margin: 0 0 10px;
    padding-bottom: 2px;
  }
  .pages::-webkit-scrollbar {
    display: none;
  }
  .chip {
    flex: none;
    scroll-snap-align: start;
    font: inherit;
    font-size: 12px;
    padding: 4px 12px;
    border-radius: 999px;
    background: var(--ez-tile);
    border: 1px solid var(--ez-line);
    color: var(--ez-muted);
    cursor: pointer;
    white-space: nowrap;
  }
  .chip:hover {
    color: var(--ez-text);
  }
  .chip.on {
    color: var(--ez-text);
    border-color: var(--ez-muted);
  }
  .chip:focus-visible {
    outline: 2px solid var(--ez-chart-1);
    outline-offset: 1px;
  }
</style>
