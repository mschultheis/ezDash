<script lang="ts">
  import { S } from '../../lib/strings'
  import type { TileDef, TileState } from '../../lib/types'

  interface Props {
    tile: TileDef
    state?: TileState
  }
  let { tile, state }: Props = $props()

  const chk = $derived(state?.check)
</script>

<div class="status-w" class:compact={tile.h <= 1}>
  {#if !chk || chk.status === 'unknown'}
    <span class="muted">{state?.error || S.loading}</span>
  {:else if chk.status}
    <!-- platform health (docker/kubernetes): the detail names source and state -->
    <span
      class="v"
      class:ok={chk.status === 'ok'}
      class:warn={chk.status === 'warn'}
      class:bad={chk.status === 'error'}
      title={chk.detail}>{chk.detail}</span
    >
  {:else if chk.up}
    <span class="v ok">{S.reachable}</span><span class="muted"> · </span><span class="v"
      >{chk.latencyMs}<span class="unit">ms</span></span
    >
  {:else}
    <span class="v bad">{S.unreachable}</span>
    {#if chk.detail}<span class="detail" title={chk.detail}>{chk.detail}</span>{/if}
  {/if}
</div>

<style>
  .status-w {
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .compact .detail {
    margin-left: 6px;
  }
  .status-w:not(.compact) .detail {
    display: block;
    margin-top: 4px;
    white-space: normal;
  }
  .v {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .ok {
    color: var(--ez-ok);
  }
  .warn {
    color: var(--ez-warn);
  }
  .bad {
    color: var(--ez-bad);
  }
  .unit {
    color: var(--ez-muted);
    font-size: 12px;
    font-weight: 500;
    margin-left: 2px;
  }
  .muted,
  .detail {
    color: var(--ez-muted);
  }
  .detail {
    font-size: 11.5px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
</style>
