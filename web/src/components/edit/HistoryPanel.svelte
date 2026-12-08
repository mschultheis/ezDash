<script lang="ts">
  // Version history of one config file: list (local time, size), diff of an
  // entry against the current content and restore (after a confirmation).
  import { onMount } from 'svelte'
  import DiffView from './DiffView.svelte'
  import Sheet from './Sheet.svelte'
  import {
    ConflictError,
    EDIT_FILES,
    ValidationError,
    getFile,
    getHistory,
    listHistory,
    restoreHistory,
    type EditFile,
    type HistoryEntry,
  } from '../../lib/editor'
  import { uiLocale } from '../../lib/locale'
  import { S4 } from '../../lib/strings_m4'

  interface Props {
    file?: EditFile
    onwritten: () => void
    onclose: () => void
    /** 409; base: the current content the restore was based on */
    onconflict: (e: ConflictError, base: string) => void
  }
  let { file: initial = 'dashboard.yaml', onwritten, onclose, onconflict }: Props = $props()

  // svelte-ignore state_referenced_locally
  let file = $state<EditFile>(initial)
  let entries = $state<HistoryEntry[] | null>(null)
  /** the opened entry with its content and the file's current content */
  let open = $state<{ entry: HistoryEntry; old: string; current: string; version: string } | null>(null)
  let busy = $state(false)
  let confirm = $state(false)
  let error = $state<string | null>(null)
  let notice = $state<string | null>(null)
  let seq = 0

  const msg = (e: unknown, def: string) => (e instanceof Error && e.message ? e.message : def)

  async function loadList(name: EditFile) {
    const s = ++seq
    entries = null
    open = null
    confirm = false
    error = null
    try {
      const r = await listHistory(name)
      if (s === seq) entries = r.entries
    } catch (e) {
      if (s === seq) error = msg(e, S4.loadFailed)
    }
  }

  onMount(() => void loadList(file))

  async function show(entry: HistoryEntry) {
    const s = ++seq
    confirm = false
    error = null
    notice = null
    try {
      const [h, cur] = await Promise.all([getHistory(file, entry.id), getFile(file)])
      if (s !== seq) return
      open = { entry, old: h.content, current: cur.content, version: cur.version }
    } catch (e) {
      if (s === seq) error = msg(e, S4.loadFailed)
    }
  }

  async function restore() {
    if (!open) return
    const o = open
    busy = true
    error = null
    try {
      await restoreHistory(file, o.entry.id, o.version)
      confirm = false
      onwritten()
      await loadList(file)
      notice = S4.restored
    } catch (e) {
      confirm = false
      if (e instanceof ConflictError) onconflict(e, o.current)
      else if (e instanceof ValidationError) error = e.message
      else error = msg(e, S4.writeFailed)
    } finally {
      busy = false
    }
  }

  const fmtTime = (iso: string) => {
    const d = new Date(iso)
    return Number.isNaN(d.getTime())
      ? iso
      : d.toLocaleString(uiLocale(), { dateStyle: 'medium', timeStyle: 'medium' }) // local time zone
  }

  function onkey(e: KeyboardEvent) {
    if (e.key !== 'Escape' || busy || e.defaultPrevented) return
    if ((e.target as HTMLElement | null)?.tagName === 'SELECT') return
    if (confirm) confirm = false
    else if (open) open = null
    else onclose()
  }
</script>

<svelte:window onkeydown={onkey} />

<Sheet title={S4.history} label={S4.historyPanel} width={640} {onclose}>
  <label class="pick">
    <span>{S4.file}</span>
    <select
      value={file}
      disabled={busy}
      onchange={(e) => {
        file = e.currentTarget.value as EditFile
        notice = null
        void loadList(file)
      }}
    >
      {#each EDIT_FILES as f (f)}<option value={f}>{f}</option>{/each}
    </select>
  </label>
  {#if error}<p class="err" role="alert">{error}</p>{/if}
  {#if notice}<p class="muted" role="status">{notice}</p>{/if}
  {#if open}
    <div class="row">
      <button type="button" onclick={() => (open = null)}>← {S4.back}</button>
      <span class="muted">{fmtTime(open.entry.time)} · {S4.bytes(open.entry.size)}</span>
    </div>
    <DiffView a={open.current} b={open.old} legend={S4.diffLegend} />
  {:else if entries}
    {#if entries.length === 0}
      <p class="muted">{S4.noHistory}</p>
    {:else}
      <ul>
        {#each entries as e (e.id)}
          <li>
            <button
              type="button"
              class="entry"
              aria-label={S4.historyEntry(fmtTime(e.time), S4.bytes(e.size))}
              onclick={() => show(e)}
            >
              <span>{fmtTime(e.time)}</span>
              <span class="muted">{S4.bytes(e.size)}</span>
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
  {#snippet footer()}
    {#if open}
      {#if confirm}
        <div class="row">
          <span>{S4.restoreConfirm}</span>
          <button type="button" class="primary" disabled={busy} onclick={restore}>{S4.restoreYes}</button>
          <button type="button" disabled={busy} onclick={() => (confirm = false)}>{S4.no}</button>
        </div>
      {:else}
        <div class="row">
          <button type="button" class="primary" disabled={busy} onclick={() => (confirm = true)}>{S4.restore}</button>
        </div>
      {/if}
    {:else}
      <div class="row"><button type="button" onclick={onclose}>{S4.close}</button></div>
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
    padding: 0 calc(var(--ez-pad-x) * 0.667);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .entry {
    width: 100%;
    display: flex;
    justify-content: space-between;
    gap: 8px;
    text-align: left;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .muted {
    margin: 0;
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
    padding: 0 calc(var(--ez-pad-x) * 0.833);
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
  .err {
    margin: 0;
    font-size: 12px;
    color: var(--ez-bad);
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
