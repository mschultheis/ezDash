import { afterEach, beforeEach, expect, test, vi } from 'vitest'

// uPlot (via AreaChart) queries matchMedia at import time; jsdom has none.
vi.hoisted(() => {
  if (typeof globalThis.matchMedia !== 'function') {
    globalThis.matchMedia = ((q: string) => ({
      matches: false,
      media: q,
      addEventListener() {},
      removeEventListener() {},
    })) as unknown as typeof matchMedia
  }
})
import { flushSync, mount, unmount } from 'svelte'
import TileDetail from './TileDetail.svelte'
import { S5 } from '../lib/strings_m5'
import type { TileDef, TileState } from '../lib/types'

const tile: TileDef = {
  id: 'nas',
  title: 'NAS',
  icon: '',
  href: 'https://nas.example',
  widget: 'status',
  w: 2,
  h: 1,
  sparkline: false,
  range: 0,
  series: [],
  values: [],
  mobile: null,
  keywords: [],
}

const state: TileState = {
  id: 'nas',
  status: 'ok',
  updated: Date.now(),
  stale: false,
  values: [{ label: 'Temp', value: 41, unit: '°C', status: 'ok' }],
  check: { up: true, latencyMs: 12.4 },
}

let target: HTMLElement
beforeEach(() => {
  target = document.createElement('div')
  document.body.appendChild(target)
  history.replaceState(null, '')
})
afterEach(() => {
  target.remove()
  vi.useRealTimers()
})

function open(props: Record<string, unknown> = {}) {
  const onclose = vi.fn()
  const app = mount(TileDetail, { target, props: { tile, state, onclose, ...props } })
  flushSync()
  return { app, onclose, dialog: target.querySelector<HTMLElement>('.ez-detail')! }
}

test('renders a modal dialog with open link, values and check latency', () => {
  const { app, dialog } = open()
  expect(dialog.getAttribute('role')).toBe('dialog')
  expect(dialog.getAttribute('aria-modal')).toBe('true')
  expect(dialog.querySelector('a')?.getAttribute('href')).toBe('https://nas.example/')
  expect(dialog.textContent).toContain(S5.open)
  expect(dialog.textContent).toContain('41')
  expect(dialog.textContent).toContain(`${S5.latency} 12 ms`)
  // no graph: no range picker
  expect(dialog.querySelector('[aria-pressed]')).toBeNull()
  unmount(app)
})

test('Esc closes', () => {
  const { app, onclose } = open()
  window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
  expect(onclose).toHaveBeenCalledOnce()
  unmount(app)
})

test('backdrop click closes, a click inside the dialog does not', () => {
  const { app, onclose, dialog } = open()
  dialog.click()
  expect(onclose).not.toHaveBeenCalled()
  ;(dialog.parentElement as HTMLElement).click()
  expect(onclose).toHaveBeenCalledOnce()
  unmount(app)
})

test('opening pushes a history entry, the back gesture (popstate) closes', () => {
  const { app, onclose } = open()
  expect(history.state).toMatchObject({ ezDetail: 'nas' })
  window.dispatchEvent(new PopStateEvent('popstate', { state: null }))
  expect(onclose).toHaveBeenCalledOnce()
  unmount(app)
})

test('useHistory=false (kiosk): no history entry', () => {
  const { app } = open({ useHistory: false })
  expect(history.state).toBeNull()
  unmount(app)
})

test('autoClose closes after the timeout; a touch in the dialog restarts it', () => {
  vi.useFakeTimers()
  const { app, onclose, dialog } = open({ autoClose: 30000, useHistory: false })
  vi.advanceTimersByTime(20000)
  dialog.dispatchEvent(new Event('pointerdown', { bubbles: true }))
  vi.advanceTimersByTime(20000)
  expect(onclose).not.toHaveBeenCalled()
  vi.advanceTimersByTime(10000)
  expect(onclose).toHaveBeenCalledOnce()
  unmount(app)
})
