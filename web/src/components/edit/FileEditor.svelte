<script lang="ts">
  // Raw editor for the three config files. Saves the whole text with the
  // version it was loaded at; the server validates (422) and refuses stale
  // versions (409, conflict dialog).
  import { onMount } from 'svelte'
  import Sheet from './Sheet.svelte'
  import { ConflictError, EDIT_FILES, ValidationError, getFile, putFile, type EditFile } from '../../lib/editor'
  import { S4 } from '../../lib/strings_m4'
  import { panels } from '../../lib/editpanels.svelte'

  interface Props {
    file?: EditFile
    /** a write succeeded: reload the dashboard (the panel stays open) */
    onwritten: () => void
    onclose: () => void
    /** 409; base: the content the write was based on */
    onconflict: (e: ConflictError, base: string) => void
  }
  let { file: initial = 'dashboard.yaml', onwritten, onclose, onconflict }: Props = $props()

  // svelte-ignore state_referenced_locally
  let file = $state<EditFile>(initial)
  let base = $state('')
  let draft = $state('')
  let version = $state('')
  let loaded = $state(false)
  let busy = $state(false)
  let error = $state<string | null>(null)
  let notice = $state<string | null>(null)
  /** discard confirmation before switching to a file (or closing: null) */
  let pending = $state<{ to: EditFile | null } | null>(null)

  const dirty = $derived(loaded && draft !== base)

  $effect(() => {
    panels.fileDirty = dirty
    return () => {
      panels.fileDirty = false
    }
  })

  async function load(name: EditFile) {
    loaded = false
    error = null
    notice = null
    try {
      const f = await getFile(name)
      if (name !== file) return // switched meanwhile
      base = f.content
      draft = f.content
      version = f.version
      loaded = true
    } catch (e) {
      error = e instanceof Error && e.message ? e.message : S4.loadFailed
    }
  }

  onMount(() => void load(file))

  function go(to: EditFile | null) {
    pending = null
    if (to === null) onclose()
    else {
      file = to
      void load(to)
    }
  }

  function request(to: EditFile | null) {
    if (dirty) pending = { to }
    else go(to)
  }

  async function save() {
    busy = true
    error = null
    notice = null
    const content = draft
    try {
      const w = await putFile(file, content, version)
      base = content
      version = w.version
      notice = S4.saved
      onwritten()
    } catch (e) {
      if (e instanceof ConflictError) onconflict(e, base)
      else if (e instanceof ValidationError) error = e.message
      else error = e instanceof Error && e.message ? e.message : S4.writeFailed
    } finally {
      busy = false
    }
  }

  function onkey(e: KeyboardEvent) {
    if (e.key !== 'Escape' || busy || e.defaultPrevented) return
    if ((e.target as HTMLElement | null)?.tagName === 'SELECT') return
    if (pending) pending = null
    else request(null)
  }
</script>

<svelte:window onkeydown={onkey} />

<Sheet title={S4.files} label={S4.fileEditor} width={640} onclose={() => request(null)}>
  <label class="pick">
    <span>{S4.file}</span>
    <select
      value={file}
      disabled={busy}
      onchange={(e) => {
        const to = e.currentTarget.value as EditFile
        e.currentTarget.value = file // stays until confirmed
        request(to)
      }}
    >
      {#each EDIT_FILES as f (f)}<option value={f}>{f}</option>{/each}
    </select>
  </label>
  {#if error}<p class="err" role="alert">{error}</p>{/if}
  {#if loaded}
    <textarea
      aria-label={S4.fileContent(file)}
      spellcheck="false"
      autocomplete="off"
      autocapitalize="off"
      wrap="off"
      bind:value={draft}
    ></textarea>
  {/if}
  {#snippet footer()}
    {#if pending}
      <div class="row">
        <span>{S4.discardConfirm}</span>
        <button type="button" class="danger" onclick={() => go(pending!.to)}>{S4.discard}</button>
        <button type="button" onclick={() => (pending = null)}>{S4.no}</button>
      </div>
    {:else}
      <div class="row">
        <button type="button" class="primary" disabled={!loaded || busy || !dirty} onclick={save}>
          {busy ? S4.saving : S4.save}
        </button>
        <button type="button" disabled={busy || !dirty} onclick={() => (draft = base)}>{S4.discard}</button>
        <span class="state" role="status">{dirty ? S4.unsaved : (notice ?? '')}</span>
      </div>
    {/if}
  {/snippet}
</Sheet>

<style>
  .pick {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 12px;
    color: var(--ez-muted);
  }
  select {
    font: inherit;
    color: var(--ez-text);
    background: var(--ez-page);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 32px;
    padding: 0 var(--ez-space-2);
  }
  textarea {
    flex: 1 1 auto;
    min-height: 50vh;
    width: 100%;
    resize: vertical;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 12px;
    line-height: 1.45;
    color: var(--ez-text);
    background: var(--ez-page);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: var(--ez-space-2);
    tab-size: 2;
    white-space: pre;
    overflow: auto;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .state {
    font-size: 12px;
    color: var(--ez-muted);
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
  button:disabled {
    opacity: 0.6;
    cursor: default;
  }
  .primary {
    border-color: var(--ez-accent);
    color: var(--ez-accent);
  }
  .danger {
    color: var(--ez-bad);
  }
  .err {
    margin: 0;
    font-size: 12px;
    color: var(--ez-bad);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  @media (pointer: coarse) {
    select {
      min-height: 44px;
      min-width: 44px;
    }
    button {
      min-height: 44px;
      min-width: 44px;
    }
  }
</style>
