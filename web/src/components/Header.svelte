<script lang="ts">
  import { useNow } from '../lib/reactive.svelte'
  import { ago, S } from '../lib/strings'
  import type { Conn, TileState } from '../lib/types'

  interface Props {
    title: string
    /** states of all tiles of the dashboard */
    states: TileState[]
    conn: Conn
    /** unix ms of the last state event, 0 = none yet */
    lastEvent: number
  }
  let { title, states, conn, lastEvent }: Props = $props()

  const clock = useNow(1000)

  const counts = $derived.by(() => {
    let warn = 0
    let error = 0
    for (const s of states) {
      if (s.status === 'warn') warn++
      else if (s.status === 'error') error++
    }
    return { warn, error }
  })

  const summary = $derived.by(() => {
    const parts: { text: string; cls: string }[] = []
    if (counts.error) parts.push({ text: S.errors(counts.error), cls: 'bad' })
    if (counts.warn) parts.push({ text: S.warnings(counts.warn), cls: 'warn' })
    return parts.length ? parts : [{ text: S.allOk, cls: '' }]
  })

  const connLabel = $derived(conn === 'live' ? S.live : conn === 'reconnecting' ? S.reconnecting : S.connecting)
</script>

<header class="top">
  <h1>{title}</h1>
  <p class="state" aria-live="polite">
    <span class="dot {conn}" role="img" aria-label={connLabel} title={connLabel}></span>
    {#each summary as p, i (p.text)}
      {#if i > 0}<span class="sep"> · </span>{/if}<span class={p.cls}>{p.text}</span>
    {/each}
    {#if conn === 'reconnecting'}
      <span class="sep"> · </span><span>{S.reconnecting}</span>
    {:else if lastEvent > 0}
      <span class="sep"> · </span><span class="age">{ago(clock.now - lastEvent)}</span>
    {/if}
  </p>
</header>

<style>
  .top {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    margin: 2px 2px 12px;
    min-width: 0;
  }
  h1 {
    font-size: 22px;
    font-weight: 700;
    letter-spacing: -0.01em;
    margin: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .state {
    margin: 0;
    color: var(--ez-muted);
    font-size: 12px;
    white-space: nowrap;
    display: flex;
    align-items: center;
    font-variant-numeric: tabular-nums;
  }
  .sep {
    white-space: pre;
  }
  .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    margin-right: 6px;
    background: var(--ez-muted);
    flex: none;
  }
  .dot.live {
    background: var(--ez-ok);
  }
  .dot.reconnecting {
    background: var(--ez-warn);
    animation: pulse 1.2s ease-in-out infinite;
  }
  .warn {
    color: var(--ez-warn);
  }
  .bad {
    color: var(--ez-bad);
  }
  @keyframes pulse {
    50% {
      opacity: 0.35;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .dot.reconnecting {
      animation: none;
    }
  }
</style>
