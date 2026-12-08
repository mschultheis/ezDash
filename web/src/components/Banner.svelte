<script lang="ts">
  import { S } from '../lib/strings'
  import { S4 } from '../lib/strings_m4'
  import { S5 } from '../lib/strings_m5'

  interface Props {
    noAuth: boolean
    /** sign-in disabled on purpose (auth.mode: none): no banner */
    noAuthAcknowledged?: boolean
    configError: string | null
    /** a valid config was loaded and stays active despite configError */
    hasValidConfig?: boolean
    /** error loading the dashboard itself */
    loadError?: string | null
    /** editors in degraded mode: open the raw file editor */
    onedit?: () => void
    /** problem with the theme file; the default theme is active */
    themeError?: string | null
  }
  let { noAuth, noAuthAcknowledged = false, configError, hasValidConfig = true, loadError = null, onedit, themeError = null }: Props = $props()
</script>

{#if loadError}
  <div class="banner bad" role="alert"><b>{S.loadError}</b> {loadError}</div>
{/if}
{#if configError}
  <div class="banner bad" role="alert">
    <b>{hasValidConfig ? S.configError : S.configErrorNoConfig}</b> <code>{configError}</code>
    {#if onedit}<button type="button" onclick={onedit}>{S4.editFile}</button>{/if}
  </div>
{/if}
{#if themeError}
  <div class="banner bad" role="alert">{S5.themeError(themeError)}</div>
{/if}
{#if noAuth && !noAuthAcknowledged}
  <div class="banner info" role="note"><span class="ic" aria-hidden="true">!</span>{S.noAuth}</div>
{/if}

<style>
  .banner {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 4px 8px;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: calc(var(--ez-pad-y) * 0.7) var(--ez-pad-x);
    margin: 0 0 var(--ez-gap);
    font-size: 12px;
    color: var(--ez-muted);
    background: var(--ez-tile);
    overflow-wrap: anywhere;
  }
  .ic {
    align-self: center;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    font-size: 10px;
    font-weight: 700;
    color: var(--ez-page);
    background: var(--ez-warn);
    flex: none;
  }
  .bad {
    color: var(--ez-text);
    border-color: var(--ez-bad);
    background: color-mix(in srgb, var(--ez-bad) 12%, var(--ez-tile));
  }
  .bad b {
    color: var(--ez-bad);
    font-weight: 600;
  }
  button {
    font: inherit;
    font-size: 12px;
    color: var(--ez-text);
    background: transparent;
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    min-height: 28px;
    padding: 0 calc(var(--ez-pad-x) * 0.833);
    cursor: pointer;
  }
  code {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 11.5px;
    white-space: pre-wrap;
  }
  @media (pointer: coarse) {
    button {
      min-height: 44px;
      min-width: 44px;
    }
  }
</style>
