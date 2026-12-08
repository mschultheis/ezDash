<script lang="ts">
  // Sources of sources.yaml: list, then a schema form per source (create,
  // change, delete). Script sources are read-only (x-ezdash-readonly): they
  // run on the server and are only configured by hand.
  import { onMount } from 'svelte'
  import SchemaForm from './SchemaForm.svelte'
  import Sheet from './Sheet.svelte'
  import { ApiError } from '../../lib/auth'
  import {
    ConflictError,
    ValidationError,
    createSource,
    deleteSource,
    getSource,
    isSourceName,
    listSources,
    putSource,
    type EditorSchema,
    type TileObj,
  } from '../../lib/editor'
  import { clean, fieldsFor, validateAll, type Field } from '../../lib/schemaform'
  import { S4 } from '../../lib/strings_m4'

  interface Props {
    schema: EditorSchema
    onwritten: () => void
    onclose: () => void
    onconflict: (e: ConflictError) => void
  }
  let { schema, onwritten, onclose, onconflict }: Props = $props()

  let names = $state<string[] | null>(null)
  /** version of sources.yaml the list (and a new source) is based on */
  let listVersion = $state('')
  /** open source: null = list; name null = new source */
  let cur = $state<{ name: string | null; type: string; version: string } | null>(null)
  let newName = $state('')
  let draft = $state<TileObj>({})
  let busy = $state(false)
  let confirmDelete = $state(false)
  let showErrors = $state(false)
  let error = $state<string | null>(null)
  let notice = $state<string | null>(null)
  let seq = 0

  const readonlyType = (t: string) => t === 'script' || schema.sources[t]?.['x-ezdash-readonly'] === true
  const newTypes = $derived(schema.sourceTypes.filter((t) => schema.sources[t] && !readonlyType(t)))
  const readonly = $derived(!!cur && (readonlyType(cur.type) || !schema.sources[cur.type]))
  // The type has its own control (picker for new sources, text otherwise).
  const fields = $derived<Field[]>(
    cur && schema.sources[cur.type] ? fieldsFor(schema.sources[cur.type], draft).filter((f) => f.key !== 'type') : [],
  )
  const hasSecrets = $derived(fields.some((f) => f.secret || !!f.secretKeys))
  const nameError = $derived(cur?.name === null && newName !== '' && !isSourceName(newName) ? S4.sourceNameHint : null)

  const msg = (e: unknown, def: string) => (e instanceof Error && e.message ? e.message : def)

  async function loadList() {
    const s = ++seq
    error = null
    try {
      const r = await listSources()
      if (s !== seq) return
      names = r.names
      listVersion = r.version
    } catch (e) {
      if (s === seq) error = msg(e, S4.loadFailed)
    }
  }

  onMount(() => void loadList())

  function reset() {
    confirmDelete = false
    showErrors = false
    error = null
    notice = null
  }

  async function openSource(name: string) {
    const s = ++seq
    reset()
    try {
      const r = await getSource(name)
      if (s !== seq) return
      draft = structuredClone(r.source)
      cur = { name, type: typeof r.source.type === 'string' ? r.source.type : '', version: r.version }
    } catch (e) {
      if (s === seq) error = msg(e, S4.loadFailed)
    }
  }

  function newSource() {
    reset()
    newName = ''
    draft = {}
    cur = { name: null, type: newTypes[0] ?? '', version: listVersion }
  }

  /** New source: switch the type, keeping only the keys the new type knows. */
  function setType(t: string) {
    if (!cur) return
    const props = schema.sources[t]?.properties ?? {}
    const kept: TileObj = {}
    for (const [k, v] of Object.entries($state.snapshot(draft) as TileObj)) if (k in props) kept[k] = v
    draft = kept
    cur = { ...cur, type: t }
  }

  function back() {
    seq++
    cur = null
    reset()
  }

  async function run(op: () => Promise<unknown>) {
    busy = true
    error = null
    try {
      await op()
      onwritten()
      cur = null
      reset()
      notice = S4.saved
      await loadList()
    } catch (e) {
      if (e instanceof ConflictError) onconflict(e)
      else if (e instanceof ValidationError) error = e.message
      else if (e instanceof ApiError && e.status === 409) error = S4.sourceExists
      else error = msg(e, S4.writeFailed)
    } finally {
      busy = false
      confirmDelete = false
    }
  }

  function save() {
    if (!cur || readonly) return
    const c = cur
    if (c.name === null && !isSourceName(newName)) {
      showErrors = true
      error = S4.sourceNameHint
      return
    }
    if (Object.keys(validateAll(fields, draft)).length) {
      showErrors = true
      error = S4.fixErrors
      return
    }
    const src = clean({ ...($state.snapshot(draft) as TileObj), type: c.type })
    void run(() => (c.name === null ? createSource(newName, src, c.version) : putSource(c.name, src, c.version)))
  }

  function remove() {
    if (!cur || cur.name === null || readonly) return
    const { name, version } = cur
    void run(() => deleteSource(name, version))
  }

  function onkey(e: KeyboardEvent) {
    if (e.key !== 'Escape' || busy || e.defaultPrevented) return
    if ((e.target as HTMLElement | null)?.tagName === 'SELECT') return
    if (confirmDelete) confirmDelete = false
    else if (cur) back()
    else onclose()
  }
</script>

<svelte:window onkeydown={onkey} />

<Sheet title={cur ? (cur.name ?? S4.newSource) : S4.sources} label={S4.sourcesEditor} {onclose}>
  {#if error}<p class="err" role="alert">{error}</p>{/if}
  {#if notice}<p class="muted" role="status">{notice}</p>{/if}
  {#if cur}
    <div><button type="button" onclick={back}>← {S4.back}</button></div>
    {#if cur.name === null}
      <label class="lbl" for="ez-src-name">{S4.sourceName}<span class="req" aria-hidden="true"> *</span></label>
      <input
        id="ez-src-name"
        type="text"
        bind:value={newName}
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        aria-invalid={nameError || (showErrors && !isSourceName(newName)) ? 'true' : undefined}
      />
      <p class="muted">{S4.sourceNameHint}</p>
      <label class="lbl" for="ez-src-type">{S4.sourceType}</label>
      <select id="ez-src-type" value={cur.type} onchange={(e) => setType(e.currentTarget.value)}>
        {#each newTypes as t (t)}<option value={t}>{t}</option>{/each}
      </select>
    {:else}
      <p class="muted">{S4.sourceType}: <code>{cur.type || '–'}</code></p>
    {/if}
    {#if readonly}
      <p class="note">{S4.scriptReadonly}</p>
    {:else if hasSecrets}
      <p class="note">{S4.secretNote}</p>
    {/if}
    <fieldset class="form" disabled={readonly || busy}>
      {#key `${cur.name ?? ''}|${cur.type}`}
        <SchemaForm {fields} bind:value={draft} path="src" {showErrors} />
      {/key}
    </fieldset>
  {:else if names}
    <div><button type="button" class="primary" onclick={newSource} disabled={newTypes.length === 0}>+ {S4.newSource}</button></div>
    {#if names.length === 0}
      <p class="muted">{S4.noSources}</p>
    {:else}
      <ul>
        {#each names as n (n)}
          <li><button type="button" class="entry" onclick={() => openSource(n)}>{n}</button></li>
        {/each}
      </ul>
    {/if}
  {/if}
  {#snippet footer()}
    {#if cur && !readonly}
      {#if confirmDelete}
        <div class="row">
          <span>{S4.sourceDeleteConfirm}</span>
          <button type="button" class="danger" disabled={busy} onclick={remove}>{S4.deleteYes}</button>
          <button type="button" disabled={busy} onclick={() => (confirmDelete = false)}>{S4.no}</button>
        </div>
      {:else}
        <div class="row">
          <button type="button" class="primary" disabled={busy} onclick={save}>{busy ? S4.saving : S4.save}</button>
          <button type="button" disabled={busy} onclick={back}>{S4.cancel}</button>
          {#if cur.name !== null}
            <span class="grow"></span>
            <button type="button" class="danger" disabled={busy} onclick={() => (confirmDelete = true)}>{S4.delete}</button>
          {/if}
        </div>
      {/if}
    {:else}
      <div class="row"><button type="button" onclick={cur ? back : onclose}>{cur ? S4.back : S4.close}</button></div>
    {/if}
  {/snippet}
</Sheet>

<style>
  .lbl {
    font-size: 12px;
    color: var(--ez-muted);
    margin-bottom: -6px;
  }
  .req {
    color: var(--ez-bad);
  }
  input[type='text'],
  select {
    font: inherit;
    color: var(--ez-text);
    background: var(--ez-page);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 32px;
    padding: 0 calc(var(--ez-pad-x) * 0.667);
    width: 100%;
    min-width: 0;
  }
  input[aria-invalid='true'] {
    border-color: var(--ez-bad);
  }
  .form {
    border: 0;
    margin: 0;
    padding: 0;
    min-width: 0;
  }
  .note {
    margin: 0;
    font-size: 12px;
    color: var(--ez-text);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: calc(var(--ez-pad-y) * 0.6) calc(var(--ez-pad-x) * 0.833);
    overflow-wrap: anywhere;
  }
  code {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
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
    text-align: left;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .grow {
    flex: 1;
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
  .danger {
    color: var(--ez-bad);
  }
  .err {
    margin: 0;
    font-size: 12px;
    color: var(--ez-bad);
    overflow-wrap: anywhere;
  }
  @media (pointer: coarse) {
    input[type='text'],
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
