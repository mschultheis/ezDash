<script lang="ts">
  import { safeHref } from '../../lib/href'
  import { S } from '../../lib/strings'
  import type { TileDef } from '../../lib/types'

  interface Props {
    tile: TileDef
  }
  let { tile }: Props = $props()

  const link = $derived(safeHref(tile.href))
  const host = $derived(link ? new URL(link).host : '')
</script>

{#if link}
  <a class="link-w" href={link} target="_blank" rel="noopener" aria-label={S.openLink(tile.title)}>
    <span class="host">{host}</span><span class="arrow" aria-hidden="true">↗</span>
  </a>
{/if}

<style>
  .link-w {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--ez-muted);
    text-decoration: none;
    min-width: 0;
  }
  .link-w:focus-visible {
    color: var(--ez-text);
  }
  @media (pointer: coarse) {
    .link-w {
      min-height: 44px;
      min-width: 44px;
    }
  }
  @media (hover: hover) {
    .link-w:hover {
      color: var(--ez-text);
    }
  }
  .host {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .arrow {
    flex: none;
    margin-left: auto;
  }
</style>
