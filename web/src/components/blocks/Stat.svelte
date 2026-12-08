<script lang="ts">
  import { formatValue } from '../../lib/format'
  import type { Status } from '../../lib/types'

  interface Props {
    label: string
    value: number | null
    unit: string
    decimals?: number
    status?: Status
    /** big: large number below the label; inline: label and value on one line */
    variant?: 'big' | 'normal' | 'inline'
    /** optional coloured swatch before the label (graph legend) */
    swatch?: string
    /** shown instead of the number when there is no value */
    text?: string
  }
  let { label, value, unit, decimals, status = 'unknown', variant = 'normal', swatch, text }: Props =
    $props()

  const f = $derived(formatValue(value, unit, decimals))
  const asText = $derived(value == null && !!text)
</script>

<div class="stat ez-stat {variant}" class:warn={status === 'warn'} class:bad={status === 'error'}>
  {#if label}
    <div class="lbl">
      {#if swatch}<i class="sw" style:background={swatch}></i>{/if}{label}
    </div>
  {/if}
  <div class="v">
    {#if asText}{text}{:else}{f.text}{#if f.unit}<span class="unit">{f.unit}</span>{/if}{/if}
  </div>
</div>

<style>
  .stat {
    min-width: 0;
  }
  .lbl {
    color: var(--ez-muted);
    font-size: 10.5px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sw {
    display: inline-block;
    width: 8px;
    height: 3px;
    border-radius: 2px;
    margin-right: 5px;
    vertical-align: middle;
  }
  .v {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .big .v {
    font-size: 22px;
    font-weight: 650;
    letter-spacing: -0.01em;
    line-height: 1.2;
  }
  .unit {
    color: var(--ez-muted);
    font-size: 12px;
    font-weight: 500;
    margin-left: 3px;
    letter-spacing: 0;
  }
  .inline {
    display: flex;
    align-items: baseline;
    gap: 6px;
  }
  /* Inline (h=1 tiles): the label gives way first and only when space is really
     short; number and unit never truncate. */
  .inline .lbl {
    flex: 0 1 auto;
    min-width: 0;
  }
  .inline .v {
    flex: none;
    overflow: visible;
  }
  /* Compact phone layout: the value comes first, labels at 11 px. */
  @media (max-width: 699.98px) {
    .lbl {
      font-size: 11px;
    }
    .stat:not(.inline) {
      display: flex;
      flex-direction: column-reverse;
    }
    .inline {
      flex-direction: row-reverse;
      justify-content: flex-end;
    }
  }
  .warn .v {
    color: var(--ez-warn);
  }
  .bad .v {
    color: var(--ez-bad);
  }
</style>
