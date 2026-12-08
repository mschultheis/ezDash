<script lang="ts">
  // Edit-mode layer over one tile: frame, tap to edit, drag handle (move) and
  // resize handle. Pointer events (mouse, touch, pen) with pointer capture;
  // the Grid turns coordinates into drop targets and sizes.
  import type { Phase } from '../../lib/editor'
  import { S4 } from '../../lib/strings_m4'

  interface Props {
    title: string
    /** "gi:ti" — the drop target the Grid finds via elementFromPoint */
    pos: string
    /** this tile is being dragged */
    dragging?: boolean
    /** drop indicator of the current drag */
    drop?: 'before' | 'after' | null
    /** drag and resize disabled (e.g. while the tile editor is open) */
    locked?: boolean
    onopen: () => void
    /** client coordinates of the drag pointer */
    ondrag: (phase: Phase, x: number, y: number) => void
    /** pointer offset since the resize started */
    onresize: (phase: Phase, dx: number, dy: number) => void
  }
  let { title, pos, dragging = false, drop = null, locked = false, onopen, ondrag, onresize }: Props = $props()

  function track(e: PointerEvent, report: (phase: Phase, ev: PointerEvent) => void) {
    if (locked || (e.pointerType === 'mouse' && e.button !== 0)) return
    e.preventDefault()
    const el = e.currentTarget as HTMLElement
    const id = e.pointerId
    el.setPointerCapture(id)
    const move = (ev: PointerEvent) => ev.pointerId === id && report('move', ev)
    const finish = (phase: Phase) => (ev: PointerEvent) => {
      if (ev.pointerId !== id) return
      el.removeEventListener('pointermove', move)
      el.removeEventListener('pointerup', up)
      el.removeEventListener('pointercancel', cancel)
      el.removeEventListener('lostpointercapture', cancel)
      report(phase, ev)
    }
    const up = finish('end')
    const cancel = finish('cancel')
    el.addEventListener('pointermove', move)
    el.addEventListener('pointerup', up)
    el.addEventListener('pointercancel', cancel)
    // Handle removed or capture lost mid-gesture (e.g. remount after SSE config).
    el.addEventListener('lostpointercapture', cancel)
    report('move', e)
  }

  function startDrag(e: PointerEvent) {
    track(e, (phase, ev) => ondrag(phase, ev.clientX, ev.clientY))
  }

  function startResize(e: PointerEvent) {
    const x0 = e.clientX
    const y0 = e.clientY
    track(e, (phase, ev) => onresize(phase, ev.clientX - x0, ev.clientY - y0))
  }
</script>

<div class="ov" class:dragging data-pos={pos} class:before={drop === 'before'} class:after={drop === 'after'}>
  <button type="button" class="hit" disabled={locked} aria-label={S4.editTile(title || S4.untitled)} onclick={onopen}></button>
  {#if !locked}
    <button
      type="button"
      class="handle drag"
      aria-label={S4.dragHandle(title || S4.untitled)}
      title={S4.dragHandle(title || S4.untitled)}
      onpointerdown={startDrag}
    >
      <svg viewBox="0 0 12 12" width="12" height="12" aria-hidden="true" fill="currentColor">
        <circle cx="4" cy="2.5" r="1.1" /><circle cx="8" cy="2.5" r="1.1" />
        <circle cx="4" cy="6" r="1.1" /><circle cx="8" cy="6" r="1.1" />
        <circle cx="4" cy="9.5" r="1.1" /><circle cx="8" cy="9.5" r="1.1" />
      </svg>
    </button>
    <button
      type="button"
      class="handle resize"
      aria-label={S4.resizeHandle(title || S4.untitled)}
      title={S4.resizeHandle(title || S4.untitled)}
      onpointerdown={startResize}
    >
      <svg viewBox="0 0 12 12" width="12" height="12" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.4">
        <path d="M11 4L4 11M11 8L8 11" />
      </svg>
    </button>
  {/if}
</div>

<style>
  .ov {
    position: absolute;
    inset: 0;
    z-index: 2;
    border: 1px dashed var(--ez-muted);
    border-radius: var(--ez-radius);
  }
  .ov.dragging {
    background: var(--ez-page);
    opacity: 0.6;
  }
  .ov.before::before,
  .ov.after::before {
    content: '';
    position: absolute;
    top: 4px;
    bottom: 4px;
    width: 3px;
    border-radius: 2px;
    background: var(--ez-accent);
  }
  .ov.before::before {
    left: 2px;
  }
  .ov.after::before {
    right: 2px;
  }
  .hit {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    background: transparent;
    border: 0;
    border-radius: var(--ez-radius);
    cursor: pointer;
    padding: 0;
  }
  .hit:disabled {
    cursor: default;
  }
  .handle {
    position: absolute;
    width: 28px;
    height: 28px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--ez-text);
    background: var(--ez-tile);
    border: 1px solid var(--ez-line);
    border-radius: var(--ez-radius);
    padding: 0;
    touch-action: none;
    user-select: none;
    -webkit-user-select: none;
  }
  .drag {
    top: 4px;
    right: 4px;
    cursor: grab;
  }
  .dragging .drag {
    cursor: grabbing;
  }
  .resize {
    right: 4px;
    bottom: 4px;
    cursor: nwse-resize;
  }
  @media (max-width: 699.98px) {
    .handle {
      width: 32px;
      height: 32px;
    }
    .resize {
      cursor: ns-resize;
    }
  }
  @media (pointer: coarse) {
    .handle {
      width: 44px;
      height: 44px;
    }
  }
</style>
