<script lang="ts">
  import { LoginError, login } from '../lib/auth'
  import { S4 } from '../lib/strings_m4'

  interface Props {
    /** built-in login is configured; otherwise only the proxy can sign in */
    loginEnabled: boolean
    onsuccess: () => void
    /** back to the dashboard (public view only) */
    onback?: () => void
  }
  let { loginEnabled, onsuccess, onback }: Props = $props()

  let username = $state('')
  let password = $state('')
  let busy = $state(false)
  let error = $state<string | null>(null)

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    if (busy) return
    busy = true
    error = null
    try {
      await login(username, password)
      password = ''
      onsuccess()
    } catch (err) {
      const kind = err instanceof LoginError ? err.kind : 'other'
      error = kind === 'invalid' ? S4.invalid : kind === 'rate' ? S4.rate : S4.loginFailed
    } finally {
      busy = false
    }
  }
</script>

<section class="login">
  {#if loginEnabled}
    <form onsubmit={submit}>
      <h2>{S4.loginTitle}</h2>
      <label>
        <span>{S4.user}</span>
        <input type="text" bind:value={username} autocomplete="username" autocapitalize="none" required />
      </label>
      <label>
        <span>{S4.password}</span>
        <input type="password" bind:value={password} autocomplete="current-password" required />
      </label>
      {#if error}<p class="err" role="alert">{error}</p>{/if}
      <button type="submit" disabled={busy}>{busy ? S4.submitting : S4.submit}</button>
      {#if onback}<button type="button" onclick={onback}>{S4.back}</button>{/if}
    </form>
  {:else}
    <div class="box">
      <p>{S4.proxyOnly}</p>
      <button type="button" onclick={() => location.reload()}>{S4.reload}</button>
    </div>
  {/if}
</section>

<style>
  .login {
    display: flex;
    justify-content: center;
    padding: calc(var(--ez-pad-y) * 2.4) 0;
  }
  form,
  .box {
    width: 100%;
    max-width: 340px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    background: var(--ez-tile);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: calc(var(--ez-pad-x) * 1.333);
  }
  h2 {
    margin: 0;
    font-size: 16px;
  }
  p {
    margin: 0;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    color: var(--ez-muted);
    font-size: 12px;
  }
  input {
    font: inherit;
    font-size: 16px; /* no iOS zoom on focus */
    color: var(--ez-text);
    background: var(--ez-page);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: calc(var(--ez-pad-y) * 0.8) calc(var(--ez-pad-x) * 0.833);
    min-height: 40px;
  }
  button {
    font: inherit;
    color: var(--ez-text);
    background: var(--ez-page);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 40px;
    padding: 0 calc(var(--ez-pad-x) * 1.167);
    cursor: pointer;
  }
  button:disabled {
    opacity: 0.6;
    cursor: default;
  }
  .err {
    color: var(--ez-bad);
    font-size: 12px;
  }
  @media (pointer: coarse) {
    input {
      min-height: 44px;
      min-width: 44px;
    }
    button {
      min-height: 44px;
      min-width: 44px;
    }
  }
</style>
