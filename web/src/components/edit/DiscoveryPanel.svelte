<script lang="ts">
  // Discovery panel (spec §6.7): every enabled provider with its last poll,
  // error and hint, the objects it skipped (with the label at fault), and
  // every discovered tile with its merge result. Placed tiles can be pinned:
  // copied into dashboard.yaml, which then wins over the discovered copy.
  import { onMount } from 'svelte'
  import Sheet from './Sheet.svelte'
  import { SD, getDiscovery, issueText, type DiscoveredTileDef, type DiscoveryInfo } from '../../lib/discovery'
  import { uiLocale } from '../../lib/locale'

  interface Props {
    /** a pin is running (here or on a tile) */
    pinning: boolean
    /** writes the tile into dashboard.yaml and reloads the dashboard */
    onpin: (id: string, tile: DiscoveredTileDef) => Promise<void>
    onclose: () => void
  }
  let { pinning, onpin, onclose }: Props = $props()

  let data = $state<DiscoveryInfo | null>(null)
  let error = $state<string | null>(null)

  async function load() {
    try {
      data = await getDiscovery()
      error = null
    } catch (e) {
      error = e instanceof Error && e.message ? e.message : SD.loadFailed
    }
  }
  onMount(() => void load())

  async function pin(id: string, tile: DiscoveredTileDef) {
    await onpin(id, tile)
    await load()
  }

  const when = (iso: string) => new Date(iso).toLocaleString(uiLocale())
</script>

<Sheet title={SD.title} label={SD.title} width={520} {onclose}>
  {#if error}
    <p class="err" role="alert">{error}</p>
  {/if}
  {#if !data}
    {#if !error}<p class="muted">{SD.loading}</p>{/if}
  {:else if data.providers.length === 0}
    <p class="muted">{SD.none}</p>
  {:else}
    {#each data.providers as p (p.name)}
      <section class="provider">
        <h3>{p.name}</h3>
        <p class="muted">
          {SD.counts(p)} ·
          {p.lastOK ? SD.lastOK(when(p.lastOK)) : SD.waiting}
        </p>
        {#if p.error}
          <p class="err" role="alert">{p.error}</p>
          {#if p.hint}<p class="hint">{SD.hint(p.hint)}</p>{/if}
        {/if}
        {#if p.issues.length}
          <h4>{SD.issues}</h4>
          <ul class="list">
            {#each p.issues as is, i (i)}
              <li class="err">{issueText(p.name, is)}</li>
            {/each}
          </ul>
        {/if}
      </section>
    {/each}

    <section>
      <h3>{SD.objects}</h3>
      {#if data.objects.length === 0}
        <p class="muted">{SD.noObjects}</p>
      {:else}
        <ul class="list objects">
          {#each data.objects as o, i (i)}
            <li>
              <div class="row">
                <span class="obj">
                  <strong>{o.tile?.title || o.id}</strong>
                  <span class="muted">{o.object} · {o.id}</span>
                </span>
                {#if o.tile}
                  {@const t = o.tile}
                  <button
                    type="button"
                    disabled={pinning}
                    title={SD.pinTitle(t.title || o.id)}
                    onclick={() => pin(o.id, t)}>{pinning ? SD.pinning : SD.pin}</button
                  >
                {/if}
              </div>
              <div class="state" class:bad={o.state === 'skipped'}>
                {SD.state(o.state)}{#if o.stale}{' · '}{SD.stale}{/if}{#if o.error}: {o.error}{/if}
              </div>
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  {/if}
</Sheet>

<style>
  section {
    margin: 0 0 var(--ez-space-3, 16px);
  }
  h3 {
    font-size: 13px;
    margin: 0 0 4px;
    text-transform: capitalize;
  }
  h4 {
    font-size: 12px;
    margin: 8px 0 4px;
    color: var(--ez-muted);
    font-weight: normal;
  }
  p {
    margin: 0 0 4px;
    font-size: 12px;
  }
  .muted {
    color: var(--ez-muted);
  }
  .err {
    color: var(--ez-bad);
    font-size: 12px;
    overflow-wrap: anywhere;
  }
  .hint {
    color: var(--ez-text);
    overflow-wrap: anywhere;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .objects li {
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: 6px 8px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .obj {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    font-size: 12px;
    overflow-wrap: anywhere;
  }
  .state {
    font-size: 11px;
    color: var(--ez-muted);
    margin-top: 2px;
    overflow-wrap: anywhere;
  }
  .state.bad {
    color: var(--ez-bad);
  }
  button {
    font: inherit;
    font-size: 12px;
    color: var(--ez-text);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 32px;
    padding: 0 var(--ez-space-2, 8px);
    cursor: pointer;
  }
  button:disabled {
    color: var(--ez-muted);
    cursor: default;
  }
  @media (pointer: coarse) {
    button {
      min-height: 44px;
    }
  }
</style>
