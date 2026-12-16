<script lang="ts">
  import { untrack, type Snippet } from 'svelte'
  import { useNow } from '../lib/reactive.svelte'
  import { useScrolled } from '../lib/scroll.svelte'
  import { ago, S } from '../lib/strings'
  import { S4 } from '../lib/strings_m4'
  import { S5 } from '../lib/strings_m5'
  import type { Conn, Me, TileState } from '../lib/types'
  import UserMenu from './UserMenu.svelte'

  interface Props {
    title: string
    /** states of all tiles of the dashboard */
    states: TileState[]
    conn: Conn
    /** unix ms of the last state event, 0 = none yet */
    lastEvent: number
    /** data comes from the offline cache: "offline" replaces the age */
    offline?: boolean
    /** signed-in state from /api/auth/me; null while unknown */
    me?: Me | null
    /** edit mode is on (Task 9) */
    editing?: boolean
    /** pencil button clicked (editors only) */
    oneditrequest?: () => void
    onlogin?: () => void
    onlogout?: () => void
    /** search icon clicked; without it there is no search icon */
    onsearch?: () => void
    /** error/warning summary clicked; without it the summary is plain text */
    onproblems?: () => void
    /** the problem list is open (summary shown pressed) */
    problemsOpen?: boolean
    /** page bar; on phones it joins the slim header row when scrolled */
    nav?: Snippet
  }
  let {
    title,
    states,
    conn,
    lastEvent,
    offline = false,
    me = null,
    editing = false,
    oneditrequest,
    onlogin,
    onlogout,
    onsearch,
    onproblems,
    problemsOpen = false,
    nav,
  }: Props = $props()

  // Phones: sticky header shrinks to one row once the page scrolls (CSS below 700 px).
  // Its last measured full and slim heights give the flow height lost when slim;
  // before the slim height is known, the whole header counts (conservative).
  let height = $state(0)
  let fullH = 0
  let slimH = 0
  const scroll = useScrolled(24, () => Math.max(0, fullH - slimH))
  const slim = $derived(scroll.scrolled)
  // Record on resize only (not on the flip itself, when the height is still the old one).
  $effect(() => {
    const h = height
    untrack(() => {
      if (slim) slimH = h
      else fullH = h
    })
  })

  // Anonymous viewer = public view; offer sign-in only if the built-in login exists.
  const showLogin = $derived(!!me && me.role === 'viewer' && !me.user && (me.loginEnabled || !!me.oidcEnabled))
  const showUser = $derived(!!me && me.role !== 'none' && !!me.user)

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

<header class="top ez-header" class:slim bind:offsetHeight={height}>
  <div class="row">
    <h1>{title}</h1>
    <p class="state" aria-live="polite">
      <span class="dot {conn}" role="img" aria-label={connLabel} title={connLabel}></span>
      {#if onproblems && (counts.error || counts.warn || problemsOpen)}
        <button
          type="button"
          class="problems"
          aria-pressed={problemsOpen}
          title={S5.problemsOpen}
          onclick={() => onproblems?.()}
        >
          {#each summary as p, i (p.text)}
            {#if i > 0}<span class="sep"> · </span>{/if}<span class={p.cls}>{p.text}</span>
          {/each}
        </button>
      {:else}
        {#each summary as p, i (p.text)}
          {#if i > 0}<span class="sep"> · </span>{/if}<span class={p.cls}>{p.text}</span>
        {/each}
      {/if}
      {#if offline}
        <span class="sep"> · </span><span class="warn">{S5.offline}</span>
      {:else if conn === 'reconnecting'}
        <span class="sep"> · </span><span>{S.reconnecting}</span>
      {:else if lastEvent > 0}
        <span class="sep age-sep"> · </span><span class="age">{ago(clock.now - lastEvent)}</span>
      {/if}
    </p>
    {#if onsearch || (me && (showLogin || showUser || me.role === 'editor'))}
      <div class="actions">
        {#if onsearch}
          <button type="button" class="icon search" aria-label={S5.search} title={S5.search} onclick={() => onsearch?.()}>
            <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round">
              <circle cx="7" cy="7" r="4.5" />
              <path d="M10.5 10.5L14 14" />
            </svg>
          </button>
        {/if}
        {#if me?.role === 'editor'}
          <button
            type="button"
            class="icon"
            class:on={editing}
            aria-label={S4.edit}
            aria-pressed={editing}
            title={S4.edit}
            onclick={() => oneditrequest?.()}
          >
            <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round">
              <path d="M2 14l1-3.5L11.5 2 14 4.5 5.5 13z" />
              <path d="M10 3.5l2.5 2.5" />
            </svg>
          </button>
        {/if}
        {#if showUser && me}
          <UserMenu name={me.user} canLogout={me.method === 'login' || me.method === 'oidc'} onlogout={() => onlogout?.()} />
        {/if}
        {#if showLogin}
          <button type="button" class="login" onclick={() => onlogin?.()}>{S4.loginButton}</button>
        {/if}
      </div>
    {/if}
  </div>
  {#if nav}<div class="nav">{@render nav()}</div>{/if}
</header>

<style>
  .top {
    margin: 2px 2px 0;
    min-width: 0;
  }
  .row {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    margin-bottom: 12px;
    min-width: 0;
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex: none;
  }
  .icon,
  .login {
    font: inherit;
    font-size: 12px;
    color: var(--ez-muted);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 28px;
    min-width: 28px;
    padding: 0 var(--ez-space-2);
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }
  .icon.on {
    color: var(--ez-text);
    border-color: var(--ez-muted);
  }
  @media (max-width: 520px) {
    .row {
      flex-wrap: wrap;
      row-gap: 6px;
    }
  }
  /* Phones: sticky, edge to edge over the body padding (--ez-inset-*, app.css),
     below the status bar / notch. Scrolled: one slim row with status, page bar
     and search; title, timestamp and the other actions are hidden. */
  @media (max-width: 699.98px) {
    .top {
      position: sticky;
      top: 0;
      z-index: 10;
      background: var(--ez-page);
      margin: 0 calc(-1 * var(--ez-inset-r, 0px)) 0 calc(-1 * var(--ez-inset-l, 0px));
      padding: calc(env(safe-area-inset-top) + 8px) var(--ez-inset-r, 0px) 0 var(--ez-inset-l, 0px);
      border-bottom: 1px solid transparent;
      transition:
        padding 150ms ease,
        border-color 150ms ease;
    }
    .row {
      margin-bottom: 8px;
    }
    .top.slim {
      display: flex;
      align-items: center;
      gap: var(--ez-space-2);
      padding-top: calc(env(safe-area-inset-top) + 4px);
      padding-bottom: 4px;
      border-bottom-color: var(--ez-line);
    }
    .slim .row {
      display: contents;
    }
    .slim h1,
    .slim .age,
    .slim .age-sep,
    .slim .actions > :not(.search) {
      display: none;
    }
    .slim .state {
      order: 0;
      flex: none;
    }
    .slim .nav {
      order: 1;
      flex: 1 1 auto;
      min-width: 0;
    }
    .slim .nav :global(.ez-pagebar) {
      margin: 0;
    }
    .slim .actions {
      order: 2;
    }
    .slim .actions:not(:has(.search)) {
      display: none;
    }
  }
  @media (max-width: 699.98px) and (prefers-reduced-motion: reduce) {
    .top {
      transition: none;
    }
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
  /* Summary as a button: looks like the text, dotted underline says "clickable";
     padding with negative margin gives a larger hit area without moving the row. */
  .problems {
    font: inherit;
    color: inherit;
    background: transparent;
    border: 0;
    border-radius: var(--ez-radius);
    padding: 6px 4px;
    margin: -6px -4px;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    white-space: nowrap;
  }
  .problems > span:not(.sep) {
    text-decoration: underline dotted;
    text-underline-offset: 3px;
  }
  .problems:hover > span:not(.sep),
  .problems[aria-pressed='true'] > span:not(.sep) {
    text-decoration-style: solid;
  }
  @media (pointer: coarse) {
    .problems {
      padding: 12px 6px;
      margin: -12px -6px;
    }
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
  @media (pointer: coarse) {
    .icon,
    .login {
      min-height: 44px;
      min-width: 44px;
    }
  }
</style>
