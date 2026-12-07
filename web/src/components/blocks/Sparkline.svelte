<script lang="ts">
  import { untrack } from 'svelte'
  import { aligned, gradientFill, mountChart, yRange, type Mounted, type Series } from '../../lib/chart'

  interface Props {
    /** [timestamps, values] */
    data: Series[] | null
    /** concrete CSS colour (uPlot draws on canvas) */
    color: string
  }
  let { data, color }: Props = $props()

  let el: HTMLDivElement
  let chart: Mounted | null = null

  const cols = (d: Series[] | null) => aligned(d && d.length >= 2 ? d.slice(0, 2) : [[], []])

  // (Re)create when the colour changes (status switch); keeps the current data.
  $effect(() => {
    const c = color
    const ch = mountChart(
      el,
      {
        legend: { show: false },
        cursor: { show: false },
        padding: [2, 0, 1, 0],
        scales: { x: { time: true }, y: { range: yRange } },
        axes: [{ show: false }, { show: false }],
        series: [{}, { stroke: c, width: 1.4, fill: gradientFill(c, 0.18), points: { show: false } }],
      },
      cols(untrack(() => data)),
    )
    chart = ch
    return () => {
      ch.destroy()
      chart = null
    }
  })

  $effect(() => {
    const d = data
    chart?.setData(cols(d))
  })
</script>

<div class="spark ez-chart" bind:this={el} aria-hidden="true"></div>

<style>
  .spark {
    flex: 1 1 0;
    min-height: 16px;
  }
</style>
