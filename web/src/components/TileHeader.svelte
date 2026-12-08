<script lang="ts">
  import { safeHref } from '../lib/href'
  import { iconText } from '../lib/icon'
  import { S } from '../lib/strings'
  import type { Status } from '../lib/types'

  interface Props {
    title: string
    icon: string
    href: string
    status: Status
    /** shown for stale tiles, e.g. "vor 4 min" */
    age?: string
    /** error detail, shown as tooltip on the status dot */
    error?: string
    /** source note, shown after the error */
    message?: string
    showDot?: boolean
  }
  let { title, icon, href, status, age, error, message, showDot = true }: Props = $props()

  const ic = $derived(iconText(icon, title))
  const link = $derived(safeHref(href))
  const dotLabel = $derived(
    [error ? `${S.status[status]}: ${error}` : S.status[status], message].filter(Boolean).join(' – '),
  )
</script>

<header class="hd ez-tile-header">
  {#if link}
    <a class="id" href={link} target="_blank" rel="noopener">
      <span class="ic" aria-hidden="true">{ic}</span><span class="nm">{title}</span>
    </a>
  {:else}
    <span class="id"><span class="ic" aria-hidden="true">{ic}</span><span class="nm">{title}</span></span>
  {/if}
  {#if age}<span class="age">{age}</span>{/if}
  {#if showDot}
    <span class="dot {status}" role="img" aria-label={dotLabel} title={dotLabel}></span>
  {/if}
</header>

<style>
  .hd {
    display: flex;
    align-items: center;
    gap: 7px;
    margin-bottom: 6px;
    min-width: 0;
    height: 18px;
    flex: none;
  }
  .id {
    display: flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
    color: inherit;
    text-decoration: none;
  }
  a.id:focus-visible .nm {
    text-decoration: underline;
    text-decoration-color: var(--ez-muted);
    text-underline-offset: 2px;
  }
  @media (pointer: coarse) {
    a.id {
      position: relative;
      z-index: 1;
    }
    /* 44 px touch target. The tile clips overflow, so it reaches up only into
       the tile's top padding (--tile-pad-y, set by Tile) and the rest downwards. */
    a.id::after {
      content: '';
      position: absolute;
      left: -6px;
      right: -6px;
      top: calc(-1 * min(13px, var(--tile-pad-y, 0px)));
      height: 44px;
      min-width: 44px;
    }
  }
  @media (hover: hover) {
    a.id:hover .nm {
      text-decoration: underline;
      text-decoration-color: var(--ez-muted);
      text-underline-offset: 2px;
    }
  }
  .ic {
    width: 18px;
    height: 18px;
    border-radius: calc(var(--ez-radius) - 3px);
    background: var(--ez-line);
    display: grid;
    place-items: center;
    font-size: 10px;
    line-height: 1;
    color: var(--ez-muted);
    flex: none;
    overflow: hidden;
  }
  .nm {
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .age {
    margin-left: auto;
    color: var(--ez-muted);
    font-size: 11px;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    margin-left: auto;
    flex: none;
    background: var(--ez-muted);
    opacity: 0.5;
  }
  .age + .dot {
    margin-left: 0;
  }
  .dot.ok {
    background: var(--ez-ok);
    opacity: 1;
  }
  .dot.warn {
    background: var(--ez-warn);
    opacity: 1;
  }
  .dot.error {
    background: var(--ez-bad);
    opacity: 1;
  }
</style>
