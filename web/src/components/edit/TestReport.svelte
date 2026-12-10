<script lang="ts">
  // Result of "Test connection": one row per step (login, request, value),
  // with the error class, its hint and, for format/no_value errors, the
  // redacted start of the answer. All strings come redacted from the server.
  import type { TraceStep } from '../../lib/editor'
  import { errorClassLabel, errorHint } from '../../lib/errors'
  import { SC } from '../../lib/strings_catalog'

  interface Props {
    steps: TraceStep[]
    /** the integration's hints by error class; they replace the default hint */
    hints?: Record<string, string>
  }
  let { steps, hints }: Props = $props()

  const failed = $derived(steps.some((s) => s.error))
</script>

<section class="report" aria-label={SC.report.title}>
  <h3>{SC.report.title}</h3>
  {#if steps.length === 0}
    <p class="muted">{SC.report.none}</p>
  {:else}
    <p class={failed ? 'bad' : 'good'} role="status">{failed ? SC.report.failed : SC.report.ok}</p>
    <ol>
      {#each steps as s, i (i)}
        <li class:fail={!!s.error}>
          <div class="head">
            <strong>{SC.report.step(s.kind)}</strong>
            {#if s.method || s.path}<code>{[s.method, s.path].filter(Boolean).join(' ')}</code>{/if}
            {#if s.label}<span>{s.label}</span>{/if}
            {#if s.status}<span class="chip">{s.status}</span>{/if}
            <span class="muted">{s.duration_ms} ms</span>
          </div>
          {#if s.content_type}<div class="muted">{SC.report.contentType}: {s.content_type}</div>{/if}
          {#if s.result}<div class="result">{s.result}</div>{/if}
          {#if s.error}
            <div class="error" role="alert">
              {#if s.error_class}<strong>{errorClassLabel(s.error_class)}</strong>:{/if}
              {s.error}
            </div>
            {#if s.error_class}
              {@const hint = hints?.[s.error_class] || errorHint({ error_class: s.error_class, hint: undefined })}
              {#if hint}<div class="muted">{hint}</div>{/if}
            {/if}
          {/if}
          {#if s.body}
            <div class="muted">{SC.report.body}</div>
            <pre>{s.body}</pre>
          {/if}
        </li>
      {/each}
    </ol>
  {/if}
</section>

<style>
  .report {
    margin-top: var(--ez-space-3);
    font-size: 12px;
  }
  h3 {
    margin: 0 0 6px;
    font-size: 13px;
  }
  p {
    margin: 0 0 6px;
  }
  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  li {
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: 6px 8px;
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
  }
  li.fail {
    border-color: var(--ez-bad);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 6px;
  }
  code {
    overflow-wrap: anywhere;
  }
  .chip {
    border: 1px solid var(--ez-line);
    border-radius: 999px;
    padding: 0 6px;
  }
  .muted {
    color: var(--ez-muted);
  }
  .good {
    color: var(--ez-ok, var(--ez-text));
  }
  .bad,
  .error {
    color: var(--ez-bad);
  }
  .error,
  .result {
    overflow-wrap: anywhere;
  }
  pre {
    margin: 0;
    max-height: 200px;
    overflow: auto;
    background: var(--ez-page);
    border-radius: var(--ez-radius);
    padding: 6px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
