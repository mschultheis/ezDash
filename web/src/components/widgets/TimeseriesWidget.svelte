<script lang="ts">
  import AreaChart from '../blocks/AreaChart.svelte'
  import Stat from '../blocks/Stat.svelte'
  import { seriesColor } from '../../lib/chart'
  import { formatValue } from '../../lib/format'
  import { useRange } from '../../lib/reactive.svelte'
  import type { Status, TileDef, TileState } from '../../lib/types'

  interface Props {
    tile: TileDef
    state?: TileState
  }
  let { tile, state }: Props = $props()

  // svelte-ignore state_referenced_locally
  const range = useRange(tile, () => state?.updated)

  const colors = $derived(tile.series.map((_, i) => seriesColor(i)))
  const labels = $derived(tile.series.map((s) => s.label))
  const unit = $derived(tile.series[0]?.unit ?? '')

  /** Current value per series: live state, else the last point of the graph. */
  function current(i: number): number | null {
    const v = state?.values?.[i]?.value
    if (v != null) return v
    const col = range.data?.data?.[i + 1]
    if (!col) return null
    for (let k = col.length - 1; k >= 0; k--) if (col[k] != null) return col[k]
    return null
  }

  const decimals = (i: number) => state?.values?.[i]?.decimals

  /** Only warn/error tint a legend value; ok stays neutral text. */
  function tint(i: number): Status {
    const s = state?.values?.[i]?.status
    return s === 'warn' || s === 'error' ? s : 'unknown'
  }

  const format = (v: number | null, i: number) => {
    const f = formatValue(v, tile.series[i]?.unit ?? '', decimals(i))
    return f.unit ? `${f.text} ${f.unit}` : f.text
  }

  const big = $derived(tile.h >= 2 && tile.series.length <= 3)
</script>

<div class="ts">
  <div class="legend" class:small={!big}>
    {#each tile.series as s, i (i)}
      <Stat
        label={s.label}
        value={current(i)}
        unit={s.unit}
        decimals={decimals(i)}
        status={tint(i)}
        variant={big ? 'big' : 'normal'}
        swatch={colors[i]}
      />
    {/each}
  </div>
  <AreaChart data={range.data?.data ?? null} {labels} {colors} {unit} {format} />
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
</style>
