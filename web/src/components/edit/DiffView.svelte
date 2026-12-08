<script lang="ts">
  // Line diff of two texts (lib/diff.ts); text only, never HTML.
  import { lineDiff, lineEndingOnly } from '../../lib/diff'
  import { S4 } from '../../lib/strings_m4'
  import { S5 } from '../../lib/strings_m5'

  interface Props {
    a: string
    b: string
    legend: string
  }
  let { a, b, legend }: Props = $props()

  const lines = $derived(lineDiff(a, b))
  const same = $derived(lines.every((l) => l.op === ' '))
  const eolOnly = $derived(same && lineEndingOnly(a, b))
</script>

<div class="diff" role="region" aria-label={S4.diff}>
  <p class="legend">{eolOnly ? S5.lineEndingsOnly : same ? S4.noChanges : legend}</p>
  <pre>{#each lines as l, i (i)}<span class="l" class:add={l.op === '+'} class:del={l.op === '-'}
        >{l.op === '-' ? '−' : l.op} {l.text}</span>{/each}</pre>
</div>

<style>
  .diff {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
  }
  .legend {
    margin: 0;
    font-size: 12px;
    color: var(--ez-muted);
  }
  pre {
    margin: 0;
    padding: var(--ez-space-2) 0;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 11.5px;
    line-height: 1.45;
    background: var(--ez-page);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    overflow: auto;
    max-height: 60vh;
  }
  .l {
    display: block;
    padding: 0 var(--ez-space-2);
    white-space: pre;
    min-width: max-content;
  }
  .add {
    color: var(--ez-ok);
    background: color-mix(in srgb, var(--ez-ok) 12%, transparent);
  }
  .del {
    color: var(--ez-bad);
    background: color-mix(in srgb, var(--ez-bad) 12%, transparent);
  }
</style>
