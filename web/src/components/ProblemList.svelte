<script lang="ts">
  import { problemPage, tileCount } from '../lib/problems'
  import { S5 } from '../lib/strings_m5'
  import type { Dashboard, TileState } from '../lib/types'
  import Grid from './Grid.svelte'

  interface Props {
    dashboard: Dashboard
    states: Record<string, TileState>
    ondetail: (id: string) => void
    onclose: () => void
  }
  let { dashboard, states, ondetail, onclose }: Props = $props()

  // Live: a tile that recovers leaves the list, a new problem joins it.
  const page = $derived(problemPage(dashboard, states))
  const empty = $derived(tileCount(page) === 0)
</script>

<section class="problems ez-problems" aria-labelledby="ez-problems-title">
  <div class="head">
    <h2 id="ez-problems-title">{S5.problemsTitle}</h2>
    <button type="button" class="close" onclick={onclose}>{S5.problemsClose}</button>
  </div>
  {#if empty}
    <p class="hint" aria-live="polite">{S5.problemsNone}</p>
  {:else}
    <p class="hint">{S5.problemsHint}</p>
    <Grid {page} {states} {ondetail} showHidden />
  {/if}
</section>

<style>
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--ez-space-3);
    margin: var(--ez-space-2) 2px 0;
  }
  h2 {
    font-size: 15px;
    font-weight: 600;
    margin: 0;
  }
  .close {
    font: inherit;
    font-size: 12px;
    color: var(--ez-muted);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 28px;
    padding: 0 var(--ez-space-2);
    cursor: pointer;
  }
  .hint {
    color: var(--ez-muted);
    font-size: 12px;
    margin: var(--ez-space-2) 2px var(--ez-space-3);
  }
  @media (pointer: coarse) {
    .close {
      min-height: 44px;
    }
  }
</style>
