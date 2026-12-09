<script lang="ts">
  // Kiosk status bar (28 px): clock, overall status, screen dots, offline and
  // config-error markers.
  import { useNow } from '../../lib/reactive.svelte'
  import { uiLocale } from '../../lib/locale'
  import { S } from '../../lib/strings'
  import { S5 } from '../../lib/strings_m5'
  import type { Conn, TileState } from '../../lib/types'

  interface Props {
    title: string
    /** states of the tiles shown by the kiosk */
    states: TileState[]
    conn: Conn
    offline: boolean
    /** number of screens and the shown one (0-based) */
    screens: number
    active: number
    paused: boolean
    configError: string | null
  }
  let { title, states, conn, offline, screens, active, paused, configError }: Props = $props()

  const clock = useNow(1000)
  const fmt = new Intl.DateTimeFormat(uiLocale(), { hour: '2-digit', minute: '2-digit', hour12: false })
  const time = $derived(fmt.format(clock.now))

  const summary = $derived.by(() => {
    let warn = 0
    let error = 0
    for (const s of states) {
      if (s.status === 'warn') warn++
      else if (s.status === 'error') error++
    }
    const parts: { text: string; cls: string }[] = []
    if (error) parts.push({ text: S.errors(error), cls: 'bad' })
    if (warn) parts.push({ text: S.warnings(warn), cls: 'warn' })
    return parts.length ? parts : [{ text: S.allOk, cls: '' }]
  })
  const connLabel = $derived(conn === 'live' ? S.live : conn === 'reconnecting' ? S.reconnecting : S.connecting)
</script>

<div class="bar ez-kiosk-status">
  <span class="time">{time}</span>
  <span class="title">{title}</span>
  <span class="state" aria-live="polite">
    <span class="dot {conn}" role="img" aria-label={connLabel} title={connLabel}></span>
    {#each summary as p, i (p.text)}
      {#if i > 0}<span class="sep"> · </span>{/if}<span class={p.cls}>{p.text}</span>
    {/each}
    {#if offline}<span class="sep"> · </span><span class="warn">{S5.offline}</span>{/if}
    {#if paused}<span class="sep"> · </span><span class="muted">{S5.kioskPaused}</span>{/if}
  </span>
  <span class="right">
    {#if configError}
      <span class="cfg" role="img" aria-label={S5.kioskConfigError} title={configError}>⚠</span>
    {/if}
    {#if screens > 1}
      <span class="pages" role="img" aria-label={S5.kioskScreen(active + 1, screens)}>
        {#each { length: screens } as _, i (i)}
          <i class="pd" class:on={i === active}></i>
        {/each}
      </span>
    {/if}
  </span>
</div>

<style>
  .bar {
    height: 28px;
    flex: none;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 0 10px;
    font-size: 12px;
    color: var(--ez-muted);
    border-bottom: 1px solid var(--ez-line);
    box-sizing: border-box;
    white-space: nowrap;
    overflow: hidden;
  }
  .time {
    color: var(--ez-text);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .title {
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }
  .state {
    display: flex;
    align-items: center;
    color: var(--ez-text);
  }
  .sep {
    white-space: pre;
    color: var(--ez-muted);
  }
  .right {
    margin-left: auto;
    display: flex;
    align-items: center;
    gap: 10px;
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
  }
  .warn,
  .cfg {
    color: var(--ez-warn);
  }
  .bad {
    color: var(--ez-bad);
  }
  .muted {
    color: var(--ez-muted);
  }
  .pages {
    display: flex;
    gap: 5px;
  }
  .pd {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--ez-line);
  }
  .pd.on {
    background: var(--ez-text);
  }
</style>
