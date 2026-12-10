<script lang="ts">
  // Bar under the header in edit mode. Without a handler a button is
  // disabled; locked (a tile editor or panel is open) disables all but "Fertig".
  import { S4 } from '../../lib/strings_m4'
  import { S5 } from '../../lib/strings_m5'
  import { SC } from '../../lib/strings_catalog'
  import { SD } from '../../lib/discovery'

  interface Props {
    onadd: () => void
    onsources?: () => void
    onfiles?: () => void
    onhistory?: () => void
    onkiosk?: () => void
    oncatalog?: () => void
    ondiscovery?: () => void
    ondone: () => void
    locked?: boolean
  }
  let { onadd, onsources, onfiles, onhistory, onkiosk, oncatalog, ondiscovery, ondone, locked = false }: Props = $props()
</script>

<div class="bar" role="toolbar" aria-label={S4.editBar}>
  <button type="button" class="primary" disabled={locked} onclick={onadd}>+ {S4.addTile}</button>
  <button type="button" disabled={locked || !onsources} onclick={() => onsources?.()}>{S4.sources}</button>
  <button type="button" disabled={locked || !onfiles} onclick={() => onfiles?.()}>{S4.files}</button>
  <button type="button" disabled={locked || !onhistory} onclick={() => onhistory?.()}>{S4.history}</button>
  <button type="button" disabled={locked || !onkiosk} onclick={() => onkiosk?.()}>{S5.kiosk}</button>
  <button type="button" disabled={locked || !oncatalog} onclick={() => oncatalog?.()}>{SC.button}</button>
  <button type="button" disabled={locked || !ondiscovery} onclick={() => ondiscovery?.()}>{SD.button}</button>
  <span class="grow"></span>
  <button type="button" class="done" onclick={ondone}>{S4.done}</button>
</div>

<style>
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: 0 0 var(--ez-gap);
    padding: var(--ez-space-2);
    background: var(--ez-tile);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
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
    padding: 0 var(--ez-space-2);
    cursor: pointer;
  }
  button:disabled {
    color: var(--ez-muted);
    cursor: default;
    opacity: 0.6;
  }
  .primary,
  .done {
    border-color: var(--ez-muted);
  }
  @media (pointer: coarse) {
    button {
      min-height: 44px;
      min-width: 44px;
    }
  }
</style>
