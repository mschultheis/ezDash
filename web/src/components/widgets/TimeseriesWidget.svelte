<script lang="ts">
  import AreaChart from '../blocks/AreaChart.svelte'
  import Stat from '../blocks/Stat.svelte'
  import { seriesColor } from '../../lib/chart'
  import { formatValue } from '../../lib/format'
  import { useRange } from '../../lib/reactive.svelte'
  import { chartModel } from '../../lib/series'
  import { S } from '../../lib/strings'
  import type { Status, TileDef, TileState } from '../../lib/types'

  interface Props {
    tile: TileDef
    state?: TileState
  }
  let { tile, state }: Props = $props()

  // svelte-ignore state_referenced_locally
  const range = useRange(tile, () => state?.updated)

  // The chart follows the range result: one column per returned series.
  const model = $derived(chartModel(range.data, tile.series))
  const n = $derived(model.columns.length)
  // Depends on the column count only, so the chart is not rebuilt per refresh.
  const colors = $derived(Array.from({ length: n }, (_, i) => seriesColor(i)))
  const labels = $derived(model.columns.map((c) => c.label))
  const unit = $derived(model.columns[0]?.unit ?? tile.series[0]?.unit ?? '')

  /** Live per-binding state applies only when columns map 1:1 to bindings. */
  const bound = (i: number) => (model.perBinding ? state?.values?.[i] : undefined)

  /** Current value per column: last point of the graph, else the live value. */
  const current = (i: number): number | null => model.columns[i]?.last ?? bound(i)?.value ?? null

  const decimals = (i: number) => bound(i)?.decimals

  /** Only warn/error tint a legend value; ok stays neutral text. */
  function tint(i: number): Status {
    const s = bound(i)?.status
    return s === 'warn' || s === 'error' ? s : 'unknown'
  }

  const format = (v: number | null, i: number) => {
    const f = formatValue(v, model.columns[i]?.unit ?? '', decimals(i))
    return f.unit ? `${f.text} ${f.unit}` : f.text
  }

  const big = $derived(tile.h >= 2 && n <= 3)
  const message = $derived(range.error ?? (model.empty ? S.noData : null))
</script>

<div class="ts">
  <div class="legend" class:small={!big}>
    {#each model.columns as c, i (i)}
      <Stat
        label={c.label}
        value={current(i)}
        unit={c.unit}
        decimals={decimals(i)}
        status={tint(i)}
        variant={big ? 'big' : 'normal'}
        swatch={colors[i]}
      />
    {/each}
  </div>
  <div class="chart">
    <AreaChart data={model.data} {labels} {colors} {unit} {format} />
    {#if message}
      <div class="msg" role="status">{message}</div>
    {/if}
  </div>
</div>

<style>
  .ts {
    display: flex;
    flex-direction: column;
    gap: 4px;
    height: 100%;
    min-height: 0;
  }
  .legend {
    display: flex;
    gap: 18px;
    min-width: 0;
    overflow: hidden;
  }
  .legend > :global(*) {
    flex: 0 1 auto;
  }
  .legend.small {
    gap: 12px;
  }
  .chart {
    position: relative;
    display: flex;
    flex: 1 1 0;
    min-height: 0;
  }
  .msg {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0 calc(var(--ez-pad-x) * 0.667);
    text-align: center;
    color: var(--ez-muted);
    font-size: 12px;
    pointer-events: none;
    overflow: hidden;
  }
</style>
