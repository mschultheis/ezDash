<script lang="ts">
  // Create and revoke kiosk tokens. The plaintext token (shown once, inside
  // the kiosk URL) lives only in this component's state: it is dropped when
  // the panel closes and never logged or stored.
  import { onDestroy, onMount } from 'svelte'
  import Sheet from './Sheet.svelte'
  import {
    createKioskToken,
    kioskTokenError,
    kioskURL,
    listKioskTokens,
    missingProfile,
    revokeAndReload,
    type KioskToken,
  } from '../../lib/kiosktokens'
  import { uiLocale } from '../../lib/locale'
  import { S5 } from '../../lib/strings_m5'
  import type { Kiosk } from '../../lib/types'

  interface Props {
    kiosks: Record<string, Kiosk>
    onclose: () => void
  }
  let { kiosks, onclose }: Props = $props()

  const profiles = $derived(Object.keys(kiosks).sort())
  let tokens = $state<KioskToken[] | null>(null)
  let name = $state('')
  let profile = $state('')
  let busy = $state(false)
  let error = $state<string | null>(null)
  let notice = $state<string | null>(null)
  /** the one-time kiosk URL of the token just created */
  let url = $state<string | null>(null)
  let field = $state<HTMLInputElement>()

  const selected = $derived(profile && profiles.includes(profile) ? profile : (profiles[0] ?? ''))

  async function load() {
    try {
      tokens = await listKioskTokens()
    } catch (e) {
      error = kioskTokenError(e)
    }
  }
  onMount(() => void load())

  function close() {
    url = null
    onclose()
  }
  onDestroy(() => {
    url = null
  })

  async function create(ev: SubmitEvent) {
    ev.preventDefault()
    if (busy || !name.trim() || !selected) return
    busy = true
    error = notice = null
    url = null
    try {
      const t = await createKioskToken(name.trim(), selected)
      url = kioskURL(location.origin, t.profile, t.token)
      name = ''
      await load()
    } catch (e) {
      error = kioskTokenError(e)
    } finally {
      busy = false
    }
  }

  async function revoke(t: KioskToken) {
    if (busy || !window.confirm(S5.revokeConfirm(t.name))) return
    busy = true
    error = notice = null
    try {
      // The list is reloaded whatever the outcome (a 404 means the token is
      // already gone).
      const r = await revokeAndReload(t.id)
      if (r.tokens) tokens = r.tokens
      error = r.error
    } finally {
      busy = false
    }
  }

  async function copy() {
    if (!url) return
    try {
      await navigator.clipboard.writeText(url)
      notice = S5.tokenCopied
    } catch {
      field?.select()
      notice = S5.tokenCopyFailed
    }
  }

  const when = (iso: string) => new Date(iso).toLocaleString(uiLocale())
</script>

<Sheet title={S5.kioskTokens} label={S5.kioskTokens} onclose={close}>
  {#if error}<p class="err" role="alert">{error}</p>{/if}
  {#if url}
    <div class="once">
      <label for="kiosk-url">{S5.tokenUrl}</label>
      <input id="kiosk-url" bind:this={field} type="text" readonly autocomplete="off" spellcheck="false" value={url} onfocus={(e) => e.currentTarget.select()} />
      <div class="row">
        <button type="button" onclick={copy}>{S5.tokenCopy}</button>
        <span class="hint" role="status">{notice ?? S5.tokenOnce}</span>
      </div>
    </div>
  {/if}
  <p class="hint">{S5.tokenScope}</p>
  {#if profiles.length === 0}
    <p class="hint">{S5.noKioskProfiles}</p>
  {:else}
    <form onsubmit={create}>
      <label for="kiosk-name">{S5.tokenName}</label>
      <input id="kiosk-name" type="text" bind:value={name} maxlength="64" placeholder={S5.tokenNamePlaceholder} autocomplete="off" />
      <label for="kiosk-profile">{S5.tokenProfile}</label>
      <select id="kiosk-profile" value={selected} onchange={(e) => (profile = e.currentTarget.value)}>
        {#each profiles as p (p)}<option value={p}>{p}</option>{/each}
      </select>
      <button type="submit" class="primary" disabled={busy || !name.trim()}>{S5.tokenCreate}</button>
    </form>
  {/if}
  {#if tokens && tokens.length === 0}
    <p class="hint">{S5.tokenEmpty}</p>
  {:else if tokens}
    <ul>
      {#each tokens as t (t.id)}
        <li>
          <div class="info">
            <strong>{t.name}</strong>
            <span class="hint">{t.profile}{#if missingProfile(t, kiosks)} <span class="missing">{S5.tokenProfileMissing}</span>{/if} · {when(t.created)}</span>
          </div>
          <button type="button" disabled={busy} onclick={() => revoke(t)}>{S5.tokenRevoke}</button>
        </li>
      {/each}
    </ul>
  {/if}
</Sheet>

<style>
  form,
  .once {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  label {
    font-size: 12px;
    color: var(--ez-muted);
  }
  input,
  select {
    font: inherit;
    font-size: 16px;
    color: var(--ez-text);
    background: var(--ez-page);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 32px;
    padding: 0 var(--ez-space-2);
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
    color: var(--ez-muted);
    cursor: default;
    opacity: 0.6;
  }
  .primary {
    border-color: var(--ez-muted);
    align-self: flex-start;
    margin-top: 4px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 6px 0;
    border-top: 1px solid var(--ez-line);
  }
  .info {
    display: flex;
    flex-direction: column;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .hint {
    font-size: 12px;
    color: var(--ez-muted);
    margin: 0;
  }
  .missing {
    color: var(--ez-warn);
  }
  .err {
    margin: 0;
    font-size: 13px;
    color: var(--ez-bad);
  }
  @media (pointer: coarse) {
    input,
    select,
    button {
      min-height: 44px;
    }
    button {
      min-width: 44px;
    }
  }
</style>
