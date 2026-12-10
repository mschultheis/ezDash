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

test('a link tile with platform health shows its status detail, not a latency', () => {
  const { app, dialog } = open({
    tile: { ...tile, widget: 'link', check: true },
    state: {
      ...state,
      status: 'error',
      values: [],
      check: { up: false, latencyMs: 0, status: 'error', detail: 'docker: unhealthy (since 3 min)' },
    },
  })
  expect(dialog.textContent).toContain('docker: unhealthy (since 3 min)')
  expect(dialog.textContent).not.toContain(S5.latency)
  unmount(app)
})

test('shows the description of a discovered tile', () => {
  const { app, dialog } = open({ tile: { ...tile, description: 'Movies and shows' } })
  expect(dialog.querySelector('.desc')?.textContent).toBe('Movies and shows')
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

// jsdom traverses history asynchronously (popstate in a later task).
const settle = () => new Promise((r) => setTimeout(r, 20))
const ezDetail = () => (history.state as { ezDetail?: string } | null)?.ezDetail

test('close button: exactly one history.back, entry gone, onclose once', async () => {
  const back = vi.spyOn(history, 'back')
  const { app, onclose, dialog } = open()
  dialog.querySelector<HTMLButtonElement>('button[aria-label="Schließen"]')!.click()
  await settle()
  expect(back).toHaveBeenCalledTimes(1)
  expect(ezDetail()).toBeUndefined()
  expect(onclose).toHaveBeenCalledOnce()
  unmount(app)
  await settle()
  expect(back).toHaveBeenCalledTimes(1)
  back.mockRestore()
})

test('Esc: exactly one history.back, entry gone', async () => {
  const back = vi.spyOn(history, 'back')
  const { app, onclose } = open()
  window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
  unmount(app) // the parent unmounts on onclose
  await settle()
  expect(back).toHaveBeenCalledTimes(1)
  expect(ezDetail()).toBeUndefined()
  expect(onclose).toHaveBeenCalledOnce()
  back.mockRestore()
})

test('back gesture closes without an extra history.back', async () => {
  const back = vi.spyOn(history, 'back')
  const { app, onclose } = open()
  back.mockClear()
  history.back() // the user's gesture
  await settle()
  expect(onclose).toHaveBeenCalledOnce()
  unmount(app)
  await settle()
  expect(back).toHaveBeenCalledTimes(1) // only the gesture itself
  expect(ezDetail()).toBeUndefined()
  back.mockRestore()
})

test('parent unmount (e.g. edit mode) pops the entry once', async () => {
  const back = vi.spyOn(history, 'back')
  const { app } = open()
  unmount(app)
  await settle()
  expect(back).toHaveBeenCalledTimes(1)
  expect(ezDetail()).toBeUndefined()
  back.mockRestore()
})

test('remount with changed tile props keeps the dialog and exactly one entry', async () => {
  const back = vi.spyOn(history, 'back')
  const first = open()
  // earlier tests leave forward entries, which a push discards: measure after open
  const len = history.length
  expect(ezDetail()).toBe('nas')
  // {#key} remount: destroy and create in the same flush
  unmount(first.app)
  const onclose = vi.fn()
  const second = mount(TileDetail, { target, props: { tile: { ...tile, sparkline: true }, state, onclose } })
  flushSync()
  await settle()
  expect(back).not.toHaveBeenCalled()
  expect(onclose).not.toHaveBeenCalled()
  expect(ezDetail()).toBe('nas')
  expect(history.length).toBe(len)
  // closing the remounted dialog still pops the one entry
  target.querySelector<HTMLButtonElement>('button[aria-label="Schließen"]')!.click()
  unmount(second)
  await settle()
  expect(back).toHaveBeenCalledTimes(1)
  expect(ezDetail()).toBeUndefined()
  back.mockRestore()
})

test('Tab stays inside the dialog', () => {
  const outside = document.createElement('button')
  document.body.appendChild(outside)
  const { app, dialog } = open()
  const focusables = [...dialog.querySelectorAll<HTMLElement>('a[href], button')]
  const last = focusables[focusables.length - 1]
  last.focus()
  dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }))
  expect(document.activeElement).toBe(focusables[0])
  focusables[0].focus()
  dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true }))
  expect(document.activeElement).toBe(last)
  unmount(app)
  outside.remove()
})
