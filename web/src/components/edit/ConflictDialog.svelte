<script lang="ts">
  // 409 on a write: shows the diff between the version the write was based
  // on and the server's current content. "Neu laden" drops the own change
  // and reloads the editor data; closing keeps the draft (e.g. to copy it).
  import { onMount } from 'svelte'
  import DiffView from './DiffView.svelte'
  import { contentOfVersion, type ConflictError } from '../../lib/editor'
  import { S4 } from '../../lib/strings_m4'

  interface Props {
    err: ConflictError
    /** content the write was based on, if the caller has it */
    base?: string | null
    onreload: () => void
    onclose: () => void
  }
  let { err, base = null, onreload, onclose }: Props = $props()

  // The own base: from the caller, else from the history (editor writes keep
  // the replaced version there).
  let found = $state<string | null>(null)
  let looking = $state(false)
  const own = $derived(base ?? found)

  onMount(() => {
    if (base !== null || !err.file || !err.baseVersion) return
    looking = true
    contentOfVersion(err.file, err.baseVersion)
      .then((c) => (found = c))
      .catch(() => (found = null))
      .finally(() => (looking = false))
  })

  function onkey(e: KeyboardEvent) {
    if (e.key === 'Escape' && !e.defaultPrevented) {
      e.preventDefault()
      onclose()
    }
  }
</script>

<!-- capture: runs before the Escape handlers of the open panel -->
<svelte:window onkeydowncapture={onkey} />

<div class="backdrop">
  <div class="dialog" role="alertdialog" aria-modal="true" aria-labelledby="ez-conflict-title">
    <h2 id="ez-conflict-title">{S4.conflict}</h2>
    {#if err.file}<p class="muted">{S4.file}: <code>{err.file}</code></p>{/if}
    <p class="muted">{S4.conflictHint}</p>
    {#if !looking}
      {#if own === null}<p class="muted">{S4.conflictNoBase}</p>{/if}
      <DiffView a={own ?? err.content} b={err.content} legend={S4.conflictLegend} />
    {/if}
    <div class="actions">
      <button type="button" class="primary" onclick={onreload}>{S4.reload}</button>
      <button type="button" onclick={onclose}>{S4.close}</button>
    </div>
  </div>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 50;
    display: grid;
    place-items: center;
    padding: var(--ez-space-4);
    background: color-mix(in srgb, var(--ez-page) 70%, transparent);
  }
  .dialog {
    width: min(720px, 100%);
    max-height: calc(100vh - 32px);
    max-height: calc(100dvh - 32px);
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: var(--ez-space-4);
    background: var(--ez-tile);
    color: var(--ez-text);
    border: 1px solid var(--ez-bad);
    border-radius: var(--ez-radius);
  }
  h2 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
  }
  .muted {
    margin: 0;
    font-size: 12px;
    color: var(--ez-muted);
  }
  code {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  button {
    font: inherit;
    font-size: 12px;
    color: var(--ez-text);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 32px;
    padding: 0 var(--ez-space-2);
    cursor: pointer;
  }
  .primary {
    border-color: var(--ez-accent);
    color: var(--ez-accent);
  }
  @media (max-width: 699.98px) {
    .backdrop {
      padding: 0;
      place-items: stretch;
    }
    .dialog {
      width: 100%;
      max-height: 100vh;
      max-height: 100dvh;
      border: 0;
      border-radius: 0;
      padding-top: calc(14px + env(safe-area-inset-top));
      padding-bottom: calc(14px + env(safe-area-inset-bottom));
    }
  }
  @media (pointer: coarse) {
    button {
      min-height: 44px;
      min-width: 44px;
    }
  }
</style>
