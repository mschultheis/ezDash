<script lang="ts">
  // Integration catalog: built-in and user templates by category. A card
  // opens a form generated from the template's params, with "Test" (runs the
  // queries once, nothing is saved) and "Add to dashboard" (appends the tile
  // to the end of a group through the normal editor write path).
  import { onMount } from 'svelte'
  import Sheet from './Sheet.svelte'
  import TestReport from './TestReport.svelte'
  import TileIcon from '../TileIcon.svelte'
  import {
    filterCatalog,
    getIntegrations,
    groupByCategory,
    paramFormFields,
    testErrorText,
    tileFromTemplate,
    validateParams,
    type CatalogCard,
    type Integrations,
    type TemplateInfo,
  } from '../../lib/catalog'
  import { ConflictError, ValidationError, createTile, getFile, testTile, type TraceStep } from '../../lib/editor'
  import { safeHref } from '../../lib/href'
  import { SC } from '../../lib/strings_catalog'
  import { S4 } from '../../lib/strings_m4'
  import type { Page } from '../../lib/types'

  interface Props {
    pages: Page[]
    /** page shown on the dashboard: the preselected target */
    pageIdx: number
    /** a tile was written: reload the dashboard */
    onwritten: () => void
    onclose: () => void
    /** 409: the file changed meanwhile; the App shows the conflict dialog */
    onconflict: (e: ConflictError) => void
  }
  let { pages, pageIdx, onwritten, onclose, onconflict }: Props = $props()

  let data = $state<Integrations | null>(null)
  let loadError = $state<string | null>(null)
  let query = $state('')
  /** key of the open card, and the chosen variant (template name) of a family */
  let openKey = $state<string | null>(null)
  let variantName = $state('')
  let values = $state<Record<string, string>>({})
  let showErrors = $state(false)
  /** the running request: Test and Add show their own busy label */
  let action = $state<'test' | 'add' | null>(null)
  const busy = $derived(action !== null)
  let error = $state<string | null>(null)
  let notice = $state<string | null>(null)
  let steps = $state<TraceStep[] | null>(null)
  let hints = $state<Record<string, string> | undefined>()
  // svelte-ignore state_referenced_locally
  let targetPage = $state(Math.min(Math.max(pageIdx, 0), Math.max(pages.length - 1, 0)))
  let targetGroup = $state(0)

  onMount(async () => {
    try {
      data = await getIntegrations()
    } catch (e) {
      loadError = e instanceof Error && e.message ? e.message : SC.loadFailed
    }
  })

  const sections = $derived(groupByCategory(filterCatalog(data?.integrations ?? [], query)))
  const cards = $derived(sections.flatMap((s) => s.items))
  const card = $derived<CatalogCard | null>(cards.find((c) => c.key === openKey) ?? null)
  const variant = $derived<TemplateInfo | null>(
    card ? (card.variants.find((v) => v.name === variantName) ?? card.variants[0]) : null,
  )
  const fields = $derived(variant ? paramFormFields(variant) : [])
  const errors = $derived(validateParams(fields, values))
  const groups = $derived(pages[targetPage]?.groups ?? [])

  function open(c: CatalogCard) {
    openKey = c.key
    variantName = c.variants[0].name
    reset()
  }

  function reset() {
    values = {}
    showErrors = false
    error = notice = null
    steps = null
    hints = undefined
  }

  function back() {
    openKey = null
    reset()
  }

  function message(e: unknown, fallback: string): string {
    return e instanceof Error && e.message ? e.message : fallback
  }

  async function run(test: boolean) {
    if (!variant || busy) return
    error = notice = null
    if (Object.keys(errors).length) {
      showErrors = true
      error = SC.fixErrors
      return
    }
    const tile = tileFromTemplate(variant, values)
    action = test ? 'test' : 'add'
    try {
      if (test) {
        steps = null
        const r = await testTile(tile)
        steps = r.steps
        hints = r.hints ?? variant.hints
      } else {
        if (!groups.length) {
          error = SC.noGroup
          return
        }
        const f = await getFile('dashboard.yaml')
        await createTile({ page: targetPage, group: Math.min(targetGroup, groups.length - 1), index: -1 }, tile, f.version)
        notice = SC.added
        onwritten()
      }
    } catch (e) {
      if (e instanceof ConflictError) onconflict(e)
      else if (e instanceof ValidationError) error = e.message
      else error = test ? testErrorText(e, SC.testFailed) : message(e, S4.writeFailed)
    } finally {
      action = null
    }
  }

  function onkey(e: KeyboardEvent) {
    if (e.key !== 'Escape' || busy || e.defaultPrevented) return
    if ((e.target as HTMLElement | null)?.tagName === 'SELECT') return
    if (card) back()
    else onclose()
  }
</script>

<svelte:window onkeydown={onkey} />

<Sheet title={card ? card.title : SC.title} label={SC.title} width={520} {onclose}>
  {#if loadError}
    <p class="err" role="alert">{loadError}</p>
  {:else if !data}
    <p class="muted">{SC.loading}</p>
  {:else if card && variant}
    <div class="detail">
      <button type="button" class="back" onclick={back}>← {SC.back}</button>
      <div class="title">
        <TileIcon icon={variant.icon ?? ''} title={card.title} size={32} />
        <div>
          <strong>{card.title}</strong>
          {#if variant.description}<div class="muted">{variant.description}</div>{/if}
        </div>
      </div>
      <div class="badges">
        {@render badges(variant)}
      </div>

      {#if card.variants.length > 1}
        <label class="field">
          <span>{SC.monitoringSystem}</span>
          <select
            value={variant.name}
            onchange={(e) => {
              variantName = e.currentTarget.value
              reset()
            }}
          >
            {#each card.variants as v (v.name)}
              <option value={v.name}>{SC.backend(v.backend ?? '')}</option>
            {/each}
          </select>
        </label>
      {/if}

      {#if fields.length === 0}<p class="muted">{SC.noParams}</p>{/if}
      {#each fields as f (variant.name + f.name)}
        {@const err = showErrors ? errors[f.name] : undefined}
        <label class="field">
          <span>{f.name}{#if f.required}<b aria-hidden="true"> *</b>{/if}</span>
          <input
            type="text"
            autocomplete="off"
            spellcheck="false"
            placeholder={f.secret ? '' : f.default}
            pattern={f.pattern}
            aria-invalid={err ? 'true' : undefined}
            bind:value={values[f.name]}
          />
          {#if f.description}<small class="muted">{f.description}</small>{/if}
          {#if f.default && f.secret}<small class="muted">{SC.defaultValue(f.default)}</small>{/if}
          {#if f.hint}<small class="muted">{f.hint}</small>{/if}
          {#if err}<small class="err">{err === 'required' ? SC.required : SC.secretInvalid}</small>{/if}
        </label>
      {/each}

      <div class="target">
        <label class="field">
          <span>{SC.page}</span>
          <select
            value={String(targetPage)}
            onchange={(e) => {
              targetPage = Number(e.currentTarget.value)
              targetGroup = 0
            }}
          >
            {#each pages as p, i (i)}<option value={String(i)}>{p.name}</option>{/each}
          </select>
        </label>
        <label class="field">
          <span>{SC.group}</span>
          <select value={String(targetGroup)} onchange={(e) => (targetGroup = Number(e.currentTarget.value))}>
            {#each groups as g, i (i)}<option value={String(i)}>{g.name || `${SC.group} ${i + 1}`}</option>{/each}
          </select>
        </label>
      </div>

      {#if error}<p class="err" role="alert">{error}</p>{/if}
      {#if notice}<p class="ok" role="status">{notice}</p>{/if}
      <div class="actions">
        <button type="button" disabled={busy} onclick={() => run(true)}>{action === 'test' ? SC.testing : SC.test}</button>
        <button type="button" class="primary" disabled={busy} onclick={() => run(false)}>{action === 'add' ? SC.adding : SC.add}</button>
      </div>
      {#if steps}<TestReport {steps} {hints} />{/if}
    </div>
  {:else}
    <input
      class="search"
      type="search"
      placeholder={SC.search}
      aria-label={SC.search}
      bind:value={query}
    />
    {#each sections as s (s.category)}
      <section>
        <h3>{SC.category(s.category)}</h3>
        <ul class="cards">
          {#each s.items as c (c.key)}
            {@const v = c.variants[0]}
            <li>
              <button type="button" class="card" onclick={() => open(c)}>
                <TileIcon icon={v.icon ?? ''} title={c.title} size={28} />
                <span class="txt">
                  <strong>{c.title}</strong>
                  {#if v.description}<span class="muted">{v.description}</span>{/if}
                  <span class="badges">
                    {#if c.variants.length > 1}
                      {#each c.variants as cv (cv.name)}<span class="badge">{SC.backend(cv.backend ?? '')}</span>{/each}
                    {:else}
                      {@render badges(v)}
                    {/if}
                  </span>
                </span>
              </button>
            </li>
          {/each}
        </ul>
      </section>
    {:else}
      <p class="muted">{SC.none}</p>
    {/each}
    {#if data.errors.length}
      <section>
        <h3>{SC.templateErrors}</h3>
        <ul class="errs">
          {#each data.errors as e, i (i)}<li class="err">{e}</li>{/each}
        </ul>
      </section>
    {/if}
  {/if}
</Sheet>

{#snippet badges(t: TemplateInfo)}
  {#if t.verified}<span class="badge v-{t.verified}">{SC.verified(t.verified)}</span>{/if}
  {#if t.service_version}<span class="badge">{SC.tested(t.service_version)}</span>{/if}
  <span class="badge">{SC.origin(t.origin)}</span>
  {#if t.docs && safeHref(t.docs)}
    <a class="badge" href={safeHref(t.docs)} target="_blank" rel="noopener">{SC.docs}</a>
  {/if}
{/snippet}

<style>
  .search,
  input[type='text'],
  select {
    font: inherit;
    color: var(--ez-text);
    background: var(--ez-page);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 32px;
    padding: 0 var(--ez-space-2);
  }
  .search {
    width: 100%;
    box-sizing: border-box;
    margin-bottom: var(--ez-space-3);
  }
  h3 {
    margin: var(--ez-space-3) 0 6px;
    font-size: 12px;
    color: var(--ez-muted);
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
  .cards,
  .errs {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .card {
    width: 100%;
    display: flex;
    gap: var(--ez-space-2);
    align-items: flex-start;
    text-align: left;
    font: inherit;
    color: var(--ez-text);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: var(--ez-space-2);
    cursor: pointer;
  }
  .card:hover {
    border-color: var(--ez-muted);
  }
  .txt {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
    font-size: 12px;
  }
  .badges {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    font-size: 11px;
  }
  .badge {
    border: 1px solid var(--ez-line);
    border-radius: 999px;
    padding: 0 6px;
    color: var(--ez-muted);
    text-decoration: none;
  }
  .v-live {
    color: var(--ez-ok);
    border-color: var(--ez-ok);
  }
  .muted {
    color: var(--ez-muted);
  }
  .err {
    color: var(--ez-bad);
    font-size: 12px;
    margin: 0;
    overflow-wrap: anywhere;
  }
  .ok {
    color: var(--ez-ok);
    font-size: 12px;
    margin: 0;
  }
  .detail {
    display: flex;
    flex-direction: column;
    gap: var(--ez-space-3);
    font-size: 12px;
  }
  .title {
    display: flex;
    gap: var(--ez-space-2);
    align-items: center;
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 4px;
    color: var(--ez-muted);
  }
  .field input[aria-invalid='true'] {
    border-color: var(--ez-bad);
  }
  .target {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--ez-space-2);
  }
  .actions {
    display: flex;
    gap: 6px;
  }
  button:not(.card) {
    font: inherit;
    font-size: 12px;
    color: var(--ez-text);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 32px;
    padding: 0 var(--ez-space-2);
    cursor: pointer;
    align-self: flex-start;
  }
  button:disabled {
    opacity: 0.6;
    cursor: default;
  }
  .primary {
    border-color: var(--ez-accent);
    color: var(--ez-accent);
  }
  @media (pointer: coarse) {
    button:not(.card),
    select,
    input[type='text'] {
      min-height: 44px;
      min-width: 44px;
    }
  }
</style>
