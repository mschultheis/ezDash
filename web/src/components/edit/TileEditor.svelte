<script lang="ts">
  // Tile dialog: right sidebar (420 px) on desktop, full-screen sheet below
  // 700 px. Edits a local draft that the App previews in the grid; saving
  // writes the full tile (PUT) or creates it (POST).
  import { onMount } from 'svelte'
  import SchemaForm from './SchemaForm.svelte'
  import {
    ConflictError,
    ValidationError,
    createTile,
    deleteTile,
    getFile,
    getTile,
    putTile,
    testTile,
    type TraceStep,
    tileForSave,
    type EditorSchema,
    type Pos,
    type TileObj,
  } from '../../lib/editor'
  import { testErrorText } from '../../lib/catalog'
  import { fieldsFor, validateAll } from '../../lib/schemaform'
  import { S4 } from '../../lib/strings_m4'
  import { SC } from '../../lib/strings_catalog'
  import TestReport from './TestReport.svelte'

  interface Props {
    schema: EditorSchema
    /** tile to edit; null: new tile at newPos */
    id: string | null
    newPos?: Pos
    /** group names of the page (choice for a new tile) */
    groups?: string[]
    /** draft changed: preview it (pos: where a new tile goes) */
    onpreview: (draft: TileObj, pos: Pos | null) => void
    /** a write succeeded: reload and close */
    onwritten: () => void
    onclose: () => void
    /** 409: the file changed meanwhile; the App shows the conflict dialog */
    onconflict: (e: ConflictError) => void
  }
  let { schema, id, newPos, groups = [], onpreview, onwritten, onclose, onconflict }: Props = $props()

  let draft = $state<TileObj>({})
  let pos = $state<Pos | null>(null)
  let version = $state('')
  let loaded = $state(false)
  let busy = $state(false)
  let error = $state<string | null>(null)
  let showErrors = $state(false)
  let confirmDelete = $state(false)
  let testing = $state(false)
  let steps = $state<TraceStep[] | null>(null)
  let hints = $state<Record<string, string> | undefined>()

  const fields = $derived(fieldsFor(schema.tile, draft))
  const isNew = $derived(id === null)

  onMount(async () => {
    try {
      if (id !== null) {
        const doc = await getTile(id)
        draft = structuredClone(doc.tile)
        pos = doc.pos
        version = doc.version
      } else {
        const f = await getFile('dashboard.yaml')
        draft = { widget: 'stat' }
        pos = newPos ?? { page: 0, group: 0, index: -1 }
        version = f.version
      }
      loaded = true
    } catch (e) {
      error = e instanceof Error && e.message ? e.message : S4.loadFailed
    }
  })

  // Live preview of every change.
  $effect(() => {
    if (!loaded) return
    const snap = $state.snapshot(draft) as TileObj
    steps = null // a test result belongs to the draft it ran on
    onpreview(snap, isNew ? $state.snapshot(pos) : null)
  })

  async function run(op: () => Promise<unknown>) {
    busy = true
    error = null
    try {
      await op()
      onwritten()
    } catch (e) {
      if (e instanceof ConflictError) onconflict(e)
      else if (e instanceof ValidationError) error = e.message
      else error = e instanceof Error && e.message ? e.message : S4.writeFailed
    } finally {
      busy = false
    }
  }

  function save() {
    if (Object.keys(validateAll(fields, draft)).length) {
      showErrors = true
      error = S4.fixErrors
      return
    }
    const t = tileForSave($state.snapshot(draft) as TileObj)
    void run(() => (id === null ? createTile(pos!, t, version) : putTile(id, t, version)))
  }

  /** "Test": run the draft's queries once, nothing is saved. */
  async function test() {
    if (Object.keys(validateAll(fields, draft)).length) {
      showErrors = true
      error = S4.fixErrors
      return
    }
    testing = true
    error = null
    steps = null
    try {
      const r = await testTile(tileForSave($state.snapshot(draft) as TileObj))
      steps = r.steps
      hints = r.hints
    } catch (e) {
      error = testErrorText(e, SC.testFailed)
    } finally {
      testing = false
    }
  }

  function duplicate() {
    if (id === null || !pos) return
    const t = tileForSave($state.snapshot(draft) as TileObj)
    delete t.id // an explicit id must stay unique
    void run(() => createTile({ ...pos!, index: pos!.index + 1 }, t, version))
  }

  function remove() {
    if (id === null) return
    void run(() => deleteTile(id, version))
  }

  function onkey(e: KeyboardEvent) {
    if (e.key !== 'Escape' || busy || e.defaultPrevented) return
    if ((e.target as HTMLElement | null)?.tagName === 'SELECT') return // closes the select only
    if (confirmDelete) confirmDelete = false
    else onclose()
  }
</script>

<svelte:window onkeydown={onkey} />

<div class="sheet" role="dialog" aria-modal="false" aria-label={S4.tileEditor}>
  <header>
    <h2>{isNew ? S4.newTile : String(draft.title || id || '')}</h2>
    <button type="button" class="x" aria-label={S4.close} onclick={onclose}>×</button>
  </header>
  <div class="body">
    {#if loaded}
      {#if isNew && groups.length > 1 && pos}
        <label class="grp">
          <span>{S4.group}</span>
          <select
            value={String(pos.group)}
            onchange={(e) => (pos = { ...pos!, group: Number(e.currentTarget.value), index: -1 })}
          >
            {#each groups as g, i (i)}
              <option value={String(i)}>{g || `${S4.group} ${i + 1}`}</option>
            {/each}
          </select>
        </label>
      {/if}
      <SchemaForm {fields} bind:value={draft} path="tile" {showErrors} />
      {#if steps}<TestReport {steps} {hints} />{/if}
    {/if}
  </div>
  <footer>
    {#if error}<p class="err" role="alert">{error}</p>{/if}
    {#if confirmDelete}
      <div class="confirm">
        <span>{S4.deleteConfirm}</span>
        <button type="button" class="danger" disabled={busy} onclick={remove}>{S4.deleteYes}</button>
        <button type="button" disabled={busy} onclick={() => (confirmDelete = false)}>{S4.no}</button>
      </div>
    {:else}
      <div class="actions">
        <button type="button" class="primary" disabled={!loaded || busy} onclick={save}>
          {busy ? S4.saving : S4.save}
        </button>
        <button type="button" disabled={busy} onclick={onclose}>{S4.cancel}</button>
        {#if typeof draft.template === 'string' && draft.template}
          <button type="button" disabled={!loaded || busy || testing} onclick={test}>
            {testing ? SC.testing : SC.test}
          </button>
        {/if}
        {#if !isNew}
          <span class="grow"></span>
          <button type="button" disabled={!loaded || busy} onclick={duplicate}>{S4.duplicate}</button>
          <button type="button" class="danger" disabled={!loaded || busy} onclick={() => (confirmDelete = true)}>
            {S4.delete}
          </button>
        {/if}
      </div>
    {/if}
  </footer>
</div>

<style>
  .sheet {
    position: fixed;
    top: 0;
    right: 0;
    bottom: 0;
    z-index: 30;
    width: 420px;
    max-width: 100vw;
    max-height: 100dvh;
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
    padding: var(--ez-space-3) var(--ez-space-4);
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
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: var(--ez-space-3) var(--ez-space-4);
  }
  .grp {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 12px;
    color: var(--ez-muted);
    margin-bottom: 10px;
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
  footer {
    border-top: 1px solid var(--ez-line);
    padding: var(--ez-space-3) var(--ez-space-4);
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .actions,
  .confirm {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .grow {
    flex: 1;
  }
  button {
    font: inherit;
    font-size: 12px;
    color: var(--ez-text);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 32px;
    min-width: 32px;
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
  .x {
    font-size: 18px;
    line-height: 1;
    padding: 0;
  }
  .err {
    margin: 0;
    font-size: 12px;
    color: var(--ez-bad);
  }
  @media (max-width: 699.98px) {
    .sheet {
      width: 100vw;
      left: 0;
      border-left: 0;
    }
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
