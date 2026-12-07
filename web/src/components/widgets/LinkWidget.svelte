<script lang="ts">
  import { S } from '../../lib/strings'
  import type { TileDef } from '../../lib/types'

  interface Props {
    tile: TileDef
  }
  let { tile }: Props = $props()

  const host = $derived.by(() => {
    try {
      return new URL(tile.href).host
    } catch {
      return tile.href
    }
  })
</script>

{#if tile.href}
  <a class="link-w" href={tile.href} target="_blank" rel="noopener" aria-label={S.openLink(tile.title)}>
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
  .link-w:hover,
  .link-w:focus-visible {
    color: var(--ez-text);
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
