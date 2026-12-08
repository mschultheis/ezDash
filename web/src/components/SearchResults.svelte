<script lang="ts">
  import { resultPage, webQuery, type Hit } from '../lib/search'
  import { S5 } from '../lib/strings_m5'
  import type { TileState } from '../lib/types'
  import Grid from './Grid.svelte'

  interface Props {
    query: string
    hits: Hit[]
    states: Record<string, TileState>
    ondetail: (id: string) => void
  }
  let { query, hits, states, ondetail }: Props = $props()

  const webMode = $derived(query.trim().startsWith('?'))
  const webText = $derived(webQuery(query))
  const page = $derived(resultPage(hits))
</script>

<div class="results">
  {#if webMode}
    <p class="hint" aria-live="polite">{webText ? S5.searchWeb(webText) : S5.searchWebEmpty}</p>
  {:else if hits.length === 0}
    <p class="hint" aria-live="polite">{S5.searchNone}</p>
  {:else}
    <Grid {page} {states} {ondetail} showHidden />
  {/if}
</div>

<style>
  .hint {
    color: var(--ez-muted);
    margin: var(--ez-space-3) 2px;
  }
</style>
