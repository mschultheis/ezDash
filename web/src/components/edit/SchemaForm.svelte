<script lang="ts">
  // Form for an object value from schema fields (lib/schemaform.ts). Edits
  // write into the bound value (a $state object of the parent); nested
  // objects and list items recurse into this component.
  import Self from './SchemaForm.svelte'
  import { isSecretKey, validateField, type Field } from '../../lib/schemaform'
  import { S4 } from '../../lib/strings_m4'
  import { S5 } from '../../lib/strings_m5'

  type Obj = Record<string, unknown>

  interface Props {
    fields: Field[]
    value: Obj | undefined
    /** id prefix of the inputs (unique per form) */
    path?: string
    /** also show "required" errors of untouched fields (after a save attempt) */
    showErrors?: boolean
  }
  let { fields, value = $bindable(), path = 'ef', showErrors = false }: Props = $props()

  function set(k: string, v: unknown) {
    if (!value) value = {}
    if (v === undefined) delete value[k]
    else value[k] = v
  }

  const get = (k: string): unknown => value?.[k]
  const id = (k: string) => `${path}-${k}`
  const str = (v: unknown) => (v === undefined || v === null ? '' : String(v))

  function err(f: Field): string | null {
    const v = get(f.key)
    const e = validateField(f, v)
    if (!e) return null
    return showErrors || (v !== undefined && v !== '') ? e : null
  }

  // ---- lists ----
  const list = (k: string): unknown[] => (Array.isArray(get(k)) ? (get(k) as unknown[]) : [])
  function addItem(f: Field) {
    set(f.key, [...list(f.key), f.item?.kind === 'object' ? {} : ''])
  }
  function removeItem(f: Field, i: number) {
    set(f.key, list(f.key).filter((_, j) => j !== i))
  }
  function setItem(f: Field, i: number, v: unknown) {
    const a = list(f.key).slice()
    a[i] = v
    set(f.key, a)
  }

  // ---- maps (string → string) ----
  const entries = (k: string): [string, unknown][] => {
    const m = get(k)
    return m && typeof m === 'object' && !Array.isArray(m) ? Object.entries(m) : []
  }
  function rebuild(k: string, es: [string, unknown][]) {
    set(k, Object.fromEntries(es))
  }
  function renameKey(f: Field, i: number, nk: string, input: HTMLInputElement) {
    const es = entries(f.key)
    if (nk === '' || es.some(([k], j) => j !== i && k === nk)) {
      input.value = es[i][0] // empty or existing key: keep the old name
      return
    }
    es[i] = [nk, es[i][1]]
    rebuild(f.key, es)
  }
  function setMapValue(f: Field, i: number, v: string) {
    const es = entries(f.key)
    es[i] = [es[i][0], v]
    rebuild(f.key, es)
  }
  function addEntry(f: Field) {
    const es = entries(f.key)
    if (es.some(([k]) => k === '')) return
    rebuild(f.key, [...es, ['', '']])
  }
  function removeEntry(f: Field, i: number) {
    rebuild(f.key, entries(f.key).filter((_, j) => j !== i))
  }
</script>

<div class="form">
  {#each fields as f (f.key)}
    {@const e = err(f)}
    <div class="field" class:wide={f.kind === 'object' || f.kind === 'list' || f.kind === 'map'}>
      {#if f.kind === 'bool'}
        <label class="check">
          <input
            type="checkbox"
            checked={get(f.key) === true}
            onchange={(ev) => set(f.key, ev.currentTarget.checked ? true : undefined)}
          />
          <span>{f.label}</span>
        </label>
      {:else if f.kind === 'readonly'}
        <span class="ro">{f.label}</span>
        <p class="hint">{S5.themeObjectHint}</p>
      {:else if f.kind === 'object'}
        <fieldset>
          <legend>{f.label}</legend>
          <Self
            fields={f.fields ?? []}
            bind:value={() => get(f.key) as Obj | undefined, (v) => set(f.key, v)}
            path={id(f.key)}
            {showErrors}
          />
        </fieldset>
      {:else if f.kind === 'list'}
        <fieldset>
          <legend>{f.label}</legend>
          {#each list(f.key) as item, i (i)}
            <div class="item">
              <div class="itemhead">
                <span>{S4.entry(i + 1)}</span>
                <button type="button" class="mini" onclick={() => removeItem(f, i)}>{S4.remove}</button>
              </div>
              {#if f.item?.kind === 'object'}
                <Self
                  fields={f.item.fields ?? []}
                  bind:value={() => item as Obj | undefined, (v) => setItem(f, i, v)}
                  path={`${id(f.key)}-${i}`}
                  {showErrors}
                />
              {:else}
                <input
                  type="text"
                  aria-label={S4.entry(i + 1)}
                  value={str(item)}
                  oninput={(ev) => setItem(f, i, ev.currentTarget.value)}
                />
              {/if}
            </div>
          {/each}
          <button
            type="button"
            class="mini"
            disabled={f.maxItems !== undefined && list(f.key).length >= f.maxItems}
            onclick={() => addItem(f)}>+ {S4.add}</button
          >
        </fieldset>
      {:else if f.kind === 'map'}
        <fieldset>
          <legend>{f.label}</legend>
          {#each entries(f.key) as [k, v], i (i)}
            {@const secret = isSecretKey(f, k)}
            <div class="row">
              <input
                type="text"
                aria-label={S4.key}
                placeholder={S4.key}
                value={k}
                autocomplete="off"
                spellcheck="false"
                onchange={(ev) => renameKey(f, i, ev.currentTarget.value, ev.currentTarget)}
              />
              <input
                type="text"
                aria-label={`${S4.value} ${k}`}
                placeholder={secret ? S4.secretHint : S4.value}
                value={str(v)}
                autocomplete="off"
                spellcheck="false"
                oninput={(ev) => setMapValue(f, i, ev.currentTarget.value)}
              />
              <button type="button" class="mini" aria-label={`${S4.remove} ${k}`} onclick={() => removeEntry(f, i)}>×</button>
            </div>
          {/each}
          <button type="button" class="mini" onclick={() => addEntry(f)}>+ {S4.add}</button>
        </fieldset>
      {:else}
        <label for={id(f.key)}>
          {f.label}{#if f.required}<span class="req" aria-hidden="true"> *</span>{/if}
          {#if f.secret}<span class="hint"> · {S4.secretHint}</span>{/if}
        </label>
        {#if f.kind === 'select'}
          <select
            id={id(f.key)}
            value={str(get(f.key))}
            onchange={(ev) => set(f.key, ev.currentTarget.value || undefined)}
          >
            <option value="">–</option>
            {#each f.options ?? [] as o (o)}
              <option value={o}>{o}</option>
            {/each}
          </select>
        {:else if f.kind === 'number'}
          <input
            id={id(f.key)}
            type="number"
            inputmode="decimal"
            step={f.integer ? 1 : 'any'}
            value={str(get(f.key))}
            oninput={(ev) => {
              const s = ev.currentTarget.value
              set(f.key, s === '' ? undefined : Number(s))
            }}
          />
        {:else}
          <input
            id={id(f.key)}
            type="text"
            value={str(get(f.key))}
            autocomplete="off"
            spellcheck={f.secret ? 'false' : undefined}
            aria-invalid={e ? 'true' : undefined}
            oninput={(ev) => set(f.key, ev.currentTarget.value)}
          />
        {/if}
      {/if}
      {#if e}<p class="err" role="alert">{e}</p>{/if}
    </div>
  {/each}
</div>

<style>
  .form {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }
  label {
    font-size: 12px;
    color: var(--ez-muted);
  }
  .check {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--ez-text);
    min-height: 28px;
  }
  .req {
    color: var(--ez-bad);
  }
  .hint {
    color: var(--ez-muted);
  }
  p.hint {
    margin: 0;
    font-size: 12px;
  }
  .ro {
    font-size: 12px;
    color: var(--ez-text);
  }
  input[type='text'],
  input[type='number'],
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
  fieldset {
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    margin: 0;
    padding: calc(var(--ez-pad-y) * 0.8) calc(var(--ez-pad-x) * 0.833) var(--ez-pad-y);
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-width: 0;
  }
  legend {
    font-size: 12px;
    color: var(--ez-muted);
    padding: 0 4px;
  }
  .item {
    border-top: 1px solid var(--ez-line);
    padding-top: calc(var(--ez-pad-y) * 0.8);
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .item:first-of-type {
    border-top: 0;
    padding-top: 0;
  }
  .itemhead {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 12px;
    color: var(--ez-muted);
  }
  .row {
    display: grid;
    grid-template-columns: minmax(0, 2fr) minmax(0, 3fr) auto;
    gap: 6px;
  }
  .mini {
    font: inherit;
    font-size: 12px;
    color: var(--ez-text);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 28px;
    min-width: 28px;
    padding: 0 calc(var(--ez-pad-x) * 0.667);
    cursor: pointer;
    align-self: flex-start;
  }
  .mini:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .err {
    margin: 0;
    font-size: 12px;
    color: var(--ez-bad);
  }
  @media (pointer: coarse) {
    .check {
      min-height: 44px;
      min-width: 44px;
    }
    input[type='text'],
    input[type='number'],
    select {
      min-height: 44px;
      min-width: 44px;
    }
    .mini {
      min-height: 44px;
      min-width: 44px;
    }
  }
</style>
