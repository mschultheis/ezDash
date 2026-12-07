<script lang="ts">
  import type { Status } from '../../lib/types'

  interface Props {
    value: number | null
    max: number
    status?: Status
  }
  let { value, max, status = 'ok' }: Props = $props()

  const pct = $derived(
    value == null || !Number.isFinite(value) || max <= 0
      ? 0
      : Math.min(100, Math.max(0, (value / max) * 100)),
  )
</script>

<div
  class="bar"
  role="meter"
  aria-valuemin={0}
  aria-valuemax={max}
  aria-valuenow={value ?? undefined}
>
  <i class={status} style:width="{pct}%"></i>
</div>

<style>
  .bar {
    height: 4px;
    border-radius: 2px;
    background: var(--ez-line);
    margin-top: 4px;
    overflow: hidden;
  }
  i {
    display: block;
    height: 100%;
    border-radius: 2px;
    background: var(--ez-ok);
    transition: width 0.4s ease;
  }
  i.warn {
    background: var(--ez-warn);
  }
  i.error {
    background: var(--ez-bad);
  }
  i.unknown {
    background: var(--ez-muted);
  }
  @media (prefers-reduced-motion: reduce) {
    i {
      transition: none;
    }
  }
</style>
