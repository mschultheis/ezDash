<script lang="ts">
  import { S4 } from '../lib/strings_m4'

  interface Props {
    name: string
    /** show the "Abmelden" entry (built-in login only) */
    canLogout: boolean
    onlogout: () => void
  }
  let { name, canLogout, onlogout }: Props = $props()

  let open = $state(false)
</script>

<svelte:window onclick={(e) => { if (open && !(e.target as Element).closest?.('.um')) open = false }} onkeydown={(e) => { if (e.key === 'Escape') open = false }} />

<div class="um">
  {#if !canLogout}
    <span class="btn plain" title={name}><span class="name">{name}</span></span>
  {:else}
  <button
    type="button"
    class="btn"
    aria-label={S4.userMenu(name)}
    aria-haspopup="menu"
    aria-expanded={open}
    onclick={() => (open = !open)}
  >
    <span class="name">{name}</span>
  </button>
  {/if}
  {#if open && canLogout}
    <div class="menu" role="menu">
      <button type="button" role="menuitem" onclick={() => { open = false; onlogout() }}>{S4.logout}</button>
    </div>
  {/if}
</div>

<style>
  .um {
    position: relative;
  }
  .btn,
  .menu button {
    font: inherit;
    font-size: 12px;
    color: var(--ez-muted);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 28px;
    padding: 0 calc(var(--ez-pad-x) * 0.833);
    cursor: pointer;
  }
  .plain {
    display: inline-flex;
    align-items: center;
    cursor: default;
  }
  .name {
    display: inline-block;
    max-width: 110px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    vertical-align: middle;
  }
  .menu {
    position: absolute;
    right: 0;
    top: calc(100% + 4px);
    z-index: 10;
    background: var(--ez-tile);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: 4px;
  }
  .menu button {
    display: block;
    width: 100%;
    color: var(--ez-text);
    white-space: nowrap;
    border: 0;
    text-align: left;
  }
  @media (pointer: coarse) {
    .btn,
    .menu button {
      min-height: 44px;
      min-width: 44px;
    }
  }
</style>
