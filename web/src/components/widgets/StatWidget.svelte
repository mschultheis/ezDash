<script lang="ts">
  import Bar from '../blocks/Bar.svelte'
  import Sparkline from '../blocks/Sparkline.svelte'
  import Stat from '../blocks/Stat.svelte'
  import { cssVar } from '../../lib/color'
  import { seriesColor } from '../../lib/chart'
  import { useRange } from '../../lib/reactive.svelte'
  import type { Status, TileDef, TileState, ValueState } from '../../lib/types'

  interface Props {
    tile: TileDef
    state?: TileState
  }
  let { tile, state }: Props = $props()

  // Up to three values; without state yet, show the configured labels with "–".
  const values: ValueState[] = $derived(
    (state?.values?.length
      ? state.values
      : tile.values.map((v) => ({ ...v, value: null, status: 'unknown' as Status }))
    ).slice(0, 3),
  )

  const compact = $derived(tile.h <= 1)
  // Narrow tall tiles stack their values (mockup: Cluster tile), others sit side by side.
  const stacked = $derived(!compact && tile.w <= 2 && values.length > 1)
  const variant = $derived(compact ? 'inline' : stacked ? 'normal' : 'big')
  const showSpark = $derived(tile.sparkline && !compact)

  // Sparkline: the graph of the first value. useRange runs once per mounted tile.
  // svelte-ignore state_referenced_locally
  const range = tile.sparkline && tile.h > 1 ? useRange(tile, () => state?.updated) : null

  const sparkColor = $derived(
    values[0]?.status === 'warn'
      ? cssVar('--ez-warn')
      : values[0]?.status === 'error'
        ? cssVar('--ez-bad')
        : seriesColor(0),
  )
</script>

<div class="stat-w" class:compact class:stacked>
  <div class="vals">
    {#each values as v, i (i)}
      <div class="val">
        <Stat
          label={v.label}
          value={v.value}
          unit={v.unit}
          decimals={v.decimals}
          status={v.status}
          text={v.text}
          {variant}
        />
        {#if v.max != null && v.max > 0}
          <Bar value={v.value} max={v.max} status={v.status} />
        {/if}
      </div>
    {/each}
  </div>
  {#if showSpark && range}
    <Sparkline data={range.data?.data ?? null} color={sparkColor} />
  {/if}
</div>

<style>
  .stat-w {
    display: flex;
    flex-direction: column;
    gap: 6px;
    height: 100%;
    min-height: 0;
  }
  .vals {
    display: flex;
    gap: 12px;
    min-width: 0;
  }
  .val {
    flex: 1 1 0;
    min-width: 0;
  }
  .stacked .vals {
    flex-direction: column;
    gap: 6px;
  }
  .compact .vals {
    gap: 14px;
  }
  .compact .val {
    flex: 0 1 auto;
    min-width: 0;
  }
  /* Narrow 1-column mobile tiles: wrap values onto a second line rather than
     ellipsizing numbers. */
  @media (max-width: 699.98px) {
    .compact .vals {
      flex-wrap: wrap;
      row-gap: 2px;
    }
  }
</style>
