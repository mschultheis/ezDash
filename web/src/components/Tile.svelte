<script lang="ts">
  import type { Snippet } from 'svelte'
  import TileHeader from './TileHeader.svelte'
  import LinkWidget from './widgets/LinkWidget.svelte'
  import StatusWidget from './widgets/StatusWidget.svelte'
  import ListWidget from './widgets/ListWidget.svelte'
  import StatWidget from './widgets/StatWidget.svelte'
  import TimeseriesWidget from './widgets/TimeseriesWidget.svelte'
  import type { MobileLayout } from '../lib/size'
  import { ago, S } from '../lib/strings'
  import { S5 } from '../lib/strings_m5'
  import { openDetailFromTap } from '../lib/detail'
  import { SD } from '../lib/discovery'
  import type { TileDef, TileState } from '../lib/types'

  interface Props {
    tile: TileDef
    state?: TileState
    /** current time, ticking every 15 s (for the stale age) */
    now: number
    /** edit-mode layer over the tile */
    overlay?: Snippet
    /** placement in the phone grid (applies below 700 px) */
    layout?: MobileLayout
    /** compact phone layout is active: widgets get the capped height */
    phone?: boolean
    /** click/tap on the tile (not on its links or buttons) opens the detail view */
    onopen?: () => void
    /** kiosk: larger figures (--ez-stat-scale) */
    variant?: 'normal' | 'kiosk'
    /** edit mode, discovered tile: shows the source-object marker and a Pin button */
    onpin?: () => void
    /** Pin shown but disabled (a sheet is open or a pin is running) */
    pinDisabled?: boolean
  }
  let { tile, state, now, overlay, layout, phone = false, onopen, variant = 'normal', onpin, pinDisabled = false }: Props =
    $props()

  function onclick(e: MouseEvent) {
    if (!onopen || !(e.target instanceof Element) || !openDetailFromTap(e.target)) return
    // Selecting text with the mouse is no click on the tile.
    if (window.getSelection?.()?.toString()) return
    onopen()
  }

  function onkeydown(e: KeyboardEvent) {
    if (!onopen || e.target !== e.currentTarget || (e.key !== 'Enter' && e.key !== ' ')) return
    e.preventDefault()
    onopen()
  }

  // Hidden on phones but rendered (edit mode): dimmed with a hint.
  const offPhone = $derived(phone && !!layout?.hide)
  // Widgets size themselves from tile.h; on phones that is the capped row count.
  const view = $derived(phone && layout ? { ...tile, h: layout.rows } : tile)

  const stale = $derived(!!state?.stale)
  const age = $derived(stale && state && state.updated > 0 ? ago(now - state.updated) : undefined)
</script>

<!-- Keyboard: the focusable tile opens with Enter/Space (onkeydown). -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<section
  class="tile ez-tile"
  class:openable={!!onopen}
  tabindex={onopen ? 0 : undefined}
  {onclick}
  {onkeydown}
  class:stale
  class:off-phone={offPhone}
  class:kiosk={variant === 'kiosk'}
  aria-label={tile.title}
  style:--w={tile.w}
  style:--h={tile.h}
  style:--ms={layout?.span ?? 6}
  style:--mr={layout?.rows ?? tile.h}
>
  <TileHeader
    title={tile.title}
    icon={tile.icon}
    iconColor={tile.icon_color}
    href={tile.href}
    status={state?.status ?? 'unknown'}
    {age}
    error={state?.error}
    message={state?.message}
    showDot={tile.widget !== 'link' || !!tile.check}
  />
  <div class="body ez-tile-body">
    {#if tile.widget === 'stat'}
      <StatWidget tile={view} {state} {phone} />
    {:else if tile.widget === 'timeseries'}
      <TimeseriesWidget tile={view} {state} />
    {:else if tile.widget === 'status'}
      <StatusWidget tile={view} {state} />
    {:else if tile.widget === 'list'}
      <ListWidget tile={view} {state} />
    {:else if tile.widget === 'link'}
      <LinkWidget tile={view} />
    {:else}
      <span class="muted">{S.unknownWidget(tile.widget)}</span>
    {/if}
  </div>
  {#if offPhone}<span class="off-hint">{S5.hiddenOnPhone}</span>{/if}
  {@render overlay?.()}
  {#if tile.discovered && onpin}
    <div class="disc">
      <button
        type="button"
        class="pin"
        disabled={pinDisabled}
        title={SD.pinTitle(tile.title)}
        aria-label={SD.pinTitle(tile.title)}
        onclick={(e) => {
          e.stopPropagation()
          onpin()
        }}>{SD.pin}</button
      >
      <span class="marker" title={SD.marker(tile.discovered)}>{SD.marker(tile.discovered)}</span>
    </div>
  {/if}
</section>

<style>
  .tile {
    grid-column: span var(--w);
    grid-row: span var(--h);
    background: var(--ez-tile);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: var(--ez-pad-y) var(--ez-pad-x);
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    position: relative;
    /* top padding, read by the tile header's touch target */
    --tile-pad-y: var(--ez-pad-y);
  }
  .body {
    flex: 1 1 auto;
    min-height: 0;
    display: flex;
    flex-direction: column;
    transition: opacity 0.3s ease;
  }
  .body > :global(*) {
    flex: 1 1 auto;
    min-height: 0;
  }
  .stale .body {
    opacity: 0.5;
  }
  .muted {
    color: var(--ez-muted);
  }
  /* Kiosk: figures readable from a distance; the kiosk screen places the tile. */
  .tile.kiosk {
    --ez-stat-scale: 1.6;
    grid-column: auto;
    grid-row: auto;
    width: 100%;
    height: 100%;
    box-sizing: border-box;
  }
  .tile.kiosk :global(.ez-stat .v) {
    font-size: calc(1em * var(--ez-stat-scale));
  }
  .tile.kiosk :global(.ez-stat.big .v) {
    font-size: calc(22px * var(--ez-stat-scale));
  }
  .tile.kiosk :global(.ez-stat .unit) {
    font-size: calc(12px * var(--ez-stat-scale));
  }
  @media (hover: hover) {
    .openable {
      cursor: pointer;
    }
  }
  .off-phone {
    opacity: 0.5;
  }
  /* Edit mode, discovered tile: not editable in place, only pinnable. */
  .disc {
    position: absolute;
    inset: 0;
    z-index: 2;
    border: 1px dashed var(--ez-accent);
    border-radius: var(--ez-radius);
    pointer-events: none;
  }
  .disc .pin {
    pointer-events: auto;
    position: absolute;
    top: 4px;
    right: 4px;
    font: inherit;
    font-size: 11px;
    color: var(--ez-text);
    background: var(--ez-tile);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 28px;
    padding: 0 8px;
    cursor: pointer;
  }
  .disc .pin:disabled {
    color: var(--ez-muted);
    cursor: default;
  }
  .disc .marker {
    position: absolute;
    left: 4px;
    right: 4px;
    bottom: 2px;
    font-size: 11px;
    color: var(--ez-muted);
    background: var(--ez-tile);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  @media (pointer: coarse) {
    .disc .pin {
      min-height: 44px;
      min-width: 44px;
    }
  }
  .off-hint {
    position: absolute;
    left: var(--ez-pad-x-c);
    bottom: 2px;
    font-size: 11px;
    color: var(--ez-muted);
    pointer-events: none;
  }
  @media (max-width: 699.98px) {
    .tile {
      grid-column: span var(--ms);
      grid-row: span var(--mr);
      padding: var(--ez-pad-y-c) var(--ez-pad-x-c);
      --tile-pad-y: var(--ez-pad-y-c);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .body {
      transition: none;
    }
  }
</style>
