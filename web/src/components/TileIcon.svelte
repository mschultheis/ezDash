<script lang="ts">
  import { iconKind, iconText } from '../lib/icon'
  import { iconPrefs } from '../lib/iconprefs.svelte'

  interface Props {
    icon: string
    title: string
    /** tile override of the dashboard icon_style */
    color?: 'mono' | 'brand'
    /** box edge in px */
    size?: number
  }
  let { icon, title, color, size = 18 }: Props = $props()

  const name = $derived((icon ?? '').trim())
  let failed = $state('') // name whose image did not load
  const named = $derived(iconKind(icon) === 'named' && failed !== name)
  const brand = $derived((color ?? iconPrefs.style) === 'brand')
  const url = $derived(`/api/icons/${name}`)
</script>

{#if named}
  <span class="ic img" style:--s="{size}px" aria-hidden="true">
    {#if brand}
      <img src={url} alt="" draggable="false" onerror={() => (failed = name)} />
    {:else}
      <span class="mask" style:--url="url({url})"></span>
      <!-- probe: a failed load swaps in the letter fallback (a CSS mask cannot report errors) -->
      <img class="probe" src={url} alt="" onerror={() => (failed = name)} />
    {/if}
  </span>
{:else}
  <span class="ic" style:--s="{size}px" aria-hidden="true">{iconText(icon, title)}</span>
{/if}

<style>
  .ic {
    width: var(--s);
    height: var(--s);
    border-radius: calc(var(--ez-radius) - 3px);
    background: var(--ez-line);
    display: grid;
    place-items: center;
    font-size: calc(var(--s) * 0.55);
    line-height: 1;
    color: var(--ez-muted);
    flex: none;
    overflow: hidden;
    position: relative;
  }
  .ic.img {
    background: none;
    overflow: visible;
  }
  img {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
  .mask {
    width: 100%;
    height: 100%;
    background: currentColor;
    color: var(--ez-text, inherit);
    mask-image: var(--url);
    -webkit-mask-image: var(--url);
    mask-repeat: no-repeat;
    -webkit-mask-repeat: no-repeat;
    mask-position: center;
    -webkit-mask-position: center;
    mask-size: contain;
    -webkit-mask-size: contain;
  }
  .probe {
    position: absolute;
    width: 1px;
    height: 1px;
    opacity: 0;
    pointer-events: none;
  }
</style>
