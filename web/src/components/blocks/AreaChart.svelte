<script lang="ts">
  import { untrack } from 'svelte'
  import type uPlot from 'uplot'
  import {
    aligned,
    axisValue,
    canHover,
    gradientFill,
    mountChart,
    themeColors,
    timeValues,
    yRange,
    type Mounted,
    type Series,
  } from '../../lib/chart'

  interface Props {
    /** data[0] = timestamps (s), data[1..] = series */
    data: Series[] | null
    labels: string[]
    /** concrete CSS colours, one per series */
    colors: string[]
    /** unit of the y axis (first series) */
    unit: string
    /** tooltip value formatter */
    format: (v: number | null, seriesIdx: number) => string
  }
  let { data, labels, colors, unit, format }: Props = $props()

  let el: HTMLDivElement
  let chart: Mounted | null = null

  let tip: { left: number; flip: boolean; time: string; rows: { label: string; color: string; value: string }[] } | null =
    $state(null)

  const tipTime = new Intl.DateTimeFormat(undefined, {
    weekday: 'short',
    hour: '2-digit',
    minute: '2-digit',
  })

  const cols = (d: Series[] | null, n: number) =>
    aligned(d && d.length === n + 1 ? d : [[], ...Array.from({ length: n }, () => [])])

  function onCursor(u: uPlot) {
    const idx = u.cursor.idx
    const left = u.cursor.left ?? -1
    if (idx == null || left < 0) {
      tip = null
      return
    }
    const ts = u.data[0][idx]
    const dpr = devicePixelRatio || 1
    tip = {
      left: left + u.bbox.left / dpr,
      flip: left > u.bbox.width / dpr / 2,
      time: tipTime.format(new Date(Number(ts) * 1000)),
      rows: labels.map((label, i) => ({
        label,
        color: colors[i],
        value: format((u.data[i + 1]?.[idx] as number | null | undefined) ?? null, i),
      })),
    }
  }

  // (Re)create when the series layout changes; keeps the current data.
  $effect(() => {
    const cs = colors
    const n = cs.length
    const u = unit
    const t = themeColors()
    const font = `10px ${t.font}`
    const hover = canHover()
    const axis = {
      stroke: t.muted,
      font,
      grid: { stroke: t.line, width: 1 },
      ticks: { show: false },
    }
    const ch = mountChart(
      el,
      {
        legend: { show: false },
        cursor: hover
          ? {
              y: false,
              drag: { x: false, y: false, setScale: false },
              points: { size: 6, width: 1.5 },
            }
          : { show: false },
        padding: [6, 4, 0, 0],
        scales: { x: { time: true }, y: { range: yRange } },
        axes: [
          { ...axis, size: 18, gap: 3, space: 64, values: timeValues },
          {
            ...axis,
            size: 40,
            gap: 4,
            space: 22,
            values: (_u: uPlot, splits: number[]) => splits.map((v) => axisValue(v, u)),
          },
        ],
        series: [
          {},
          ...cs.map((c, i) => ({
            label: untrack(() => labels[i]) ?? '',
            stroke: c,
            width: 1.6,
            fill: gradientFill(c, 0.35),
            points: { show: false },
          })),
        ],
        hooks: hover ? { setCursor: [onCursor] } : {},
      },
      cols(
        untrack(() => data),
        n,
      ),
    )
    chart = ch
    return () => {
      ch.destroy()
      chart = null
      tip = null
    }
  })

  $effect(() => {
    const d = data
    chart?.setData(cols(d, colors.length))
  })
</script>

<div class="area ez-chart" bind:this={el} role="img" aria-label={labels.join(', ')}>
  {#if tip}
    <div class="tip" class:flip={tip.flip} style:left="{tip.left}px">
      <div class="time">{tip.time}</div>
      {#each tip.rows as r (r.label)}
        <div class="row">
          <i style:background={r.color}></i><span class="l">{r.label}</span><b>{r.value}</b>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .area {
    flex: 1 1 0;
    min-height: 40px;
  }
  .tip {
    position: absolute;
    top: 4px;
    z-index: 2;
    pointer-events: none;
    background: var(--ez-page);
    border: 1px solid var(--ez-line);
    border-radius: calc(var(--ez-radius) - 2px);
    padding: 5px 8px;
    font-size: 11px;
    white-space: nowrap;
    transform: translateX(10px);
  }
  .tip.flip {
    transform: translateX(calc(-100% - 10px));
  }
  .time {
    color: var(--ez-muted);
    margin-bottom: 2px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .row i {
    width: 8px;
    height: 3px;
    border-radius: 2px;
  }
  .l {
    color: var(--ez-muted);
    flex: 1;
  }
  b {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    margin-left: 8px;
  }
</style>
