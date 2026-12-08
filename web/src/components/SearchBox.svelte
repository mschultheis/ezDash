<script lang="ts">
  import { onMount } from 'svelte'
  import { S5 } from '../lib/strings_m5'

  interface Props {
    query: string
    /** Enter pressed; the parent decides (first hit / web search) */
    onsubmit: () => void
    /** Esc or the close button: the parent clears the query and hides the box */
    onclose: () => void
  }
  let { query = $bindable(), onsubmit, onclose }: Props = $props()

  let input = $state<HTMLInputElement | null>(null)

  export function focus() {
    input?.focus()
    input?.select()
  }

  onMount(() => input?.focus())

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      onclose()
    } else if (e.key === 'Enter' && !e.isComposing) {
      e.preventDefault()
      onsubmit()
    }
  }
</script>

<div class="ez-search" role="search">
  <input
    bind:this={input}
    bind:value={query}
    type="search"
    inputmode="search"
    enterkeyhint="search"
    autocomplete="off"
    autocapitalize="off"
    spellcheck="false"
    placeholder={S5.searchPlaceholder}
    aria-label={S5.search}
    {onkeydown}
  />
  <button type="button" class="close" aria-label={S5.searchClose} title={S5.searchClose} onclick={onclose}>
    <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round">
      <path d="M3.5 3.5l9 9M12.5 3.5l-9 9" />
    </svg>
  </button>
</div>

<style>
  .ez-search {
    display: flex;
    gap: var(--ez-space-2);
    margin: 0 2px var(--ez-space-3);
  }
  input {
    flex: 1 1 auto;
    min-width: 0;
    font: inherit;
    font-size: 14px;
    color: var(--ez-text);
    background: var(--ez-card, transparent);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 32px;
    padding: 0 var(--ez-space-3);
  }
  /* Only our ✕ clears the field; hide the browser's own clear button. */
  input::-webkit-search-cancel-button {
    -webkit-appearance: none;
    display: none;
  }
  input:focus-visible {
    outline: 2px solid var(--ez-muted);
    outline-offset: 1px;
  }
  .close {
    font: inherit;
    color: var(--ez-muted);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-width: 32px;
    min-height: 32px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
  }
  @media (max-width: 699.98px), (pointer: coarse) {
    input {
      font-size: 16px; /* no iOS zoom on focus */
    }
  }
  @media (pointer: coarse) {
    input,
    .close {
      min-height: 44px;
    }
    .close {
      min-width: 44px;
    }
  }
</style>
