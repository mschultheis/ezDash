<script lang="ts">
  // Side panel of the edit mode (sources, files, history): a right sidebar
  // on desktop, a full-screen sheet below 700 px.
  import type { Snippet } from 'svelte'
  import { S4 } from '../../lib/strings_m4'

  interface Props {
    title: string
    label: string
    /** desktop width in px */
    width?: number
    onclose: () => void
    children: Snippet
    footer?: Snippet
  }
  let { title, label, width = 420, onclose, children, footer }: Props = $props()
</script>

<div class="sheet" role="dialog" aria-modal="false" aria-label={label} style:--w={`${width}px`}>
  <header>
    <h2>{title}</h2>
    <button type="button" class="x" aria-label={S4.close} onclick={onclose}>×</button>
  </header>
  <div class="body">{@render children()}</div>
  {#if footer}<footer>{@render footer()}</footer>{/if}
</div>

<style>
  .sheet {
    position: fixed;
    top: 0;
    right: 0;
    bottom: 0;
    z-index: 30;
    width: var(--w);
    max-width: 100vw;
    display: flex;
    flex-direction: column;
    background: var(--ez-tile);
    border-left: 1px solid var(--ez-line);
    color: var(--ez-text);
    padding-top: env(safe-area-inset-top);
    padding-bottom: env(safe-area-inset-bottom);
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: calc(var(--ez-pad-y) * 1.2) calc(var(--ez-pad-x) * 1.167);
    border-bottom: 1px solid var(--ez-line);
  }
  h2 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .body {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: calc(var(--ez-pad-y) * 1.2) calc(var(--ez-pad-x) * 1.167);
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  footer {
    border-top: 1px solid var(--ez-line);
    padding: var(--ez-pad-y) calc(var(--ez-pad-x) * 1.167);
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .x {
    font: inherit;
    font-size: 18px;
    line-height: 1;
    color: var(--ez-text);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 32px;
    min-width: 32px;
    padding: 0;
    cursor: pointer;
  }
  @media (max-width: 699.98px) {
    .sheet {
      width: 100vw;
      left: 0;
      border-left: 0;
    }
  }
  @media (pointer: coarse) {
    .x {
      min-height: 44px;
      min-width: 44px;
    }
  }
</style>
