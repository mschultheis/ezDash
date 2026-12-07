<script lang="ts">
  // Bar under the header in edit mode. Sources, files and history are wired
  // in Task 10; without a handler their buttons are disabled.
  import { S4 } from '../../lib/strings_m4'

  interface Props {
    onadd: () => void
    onsources?: () => void
    onfiles?: () => void
    onhistory?: () => void
    ondone: () => void
  }
  let { onadd, onsources, onfiles, onhistory, ondone }: Props = $props()
</script>

<div class="bar" role="toolbar" aria-label={S4.editBar}>
  <button type="button" class="primary" onclick={onadd}>+ {S4.addTile}</button>
  <button type="button" disabled={!onsources} onclick={() => onsources?.()}>{S4.sources}</button>
  <button type="button" disabled={!onfiles} onclick={() => onfiles?.()}>{S4.files}</button>
  <button type="button" disabled={!onhistory} onclick={() => onhistory?.()}>{S4.history}</button>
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
    padding: 6px;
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
    padding: 0 10px;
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
</style>
