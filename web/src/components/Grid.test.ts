import { afterEach, expect, test, vi } from 'vitest'

// uPlot (via the widgets) queries matchMedia at import time; jsdom has none.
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
import Grid from './Grid.svelte'
import { S5 } from '../lib/strings_m5'
import type { Page, TileDef } from '../lib/types'

function tile(id: string, p: Partial<TileDef> = {}): TileDef {
  return {
    id,
    title: id,
    icon: '',
    href: '',
    widget: 'link',
    w: 1,
    h: 1,
    sparkline: false,
    range: 0,
    series: [],
    values: [],
    mobile: null,
    keywords: [],
    ...p,
  }
}

const page: Page = {
  name: 'p',
  groups: [{ name: '', showTitle: false, tiles: [tile('shown'), tile('gone', { mobile: { w: 0, h: 0, hide: true } })] }],
}

function setWidth(w: number) {
  Object.defineProperty(window, 'innerWidth', { value: w, configurable: true })
}

afterEach(() => setWidth(1024))

function render(width: number, editing: boolean) {
  setWidth(width)
  const target = document.createElement('div')
  const app = mount(Grid, { target, props: { page, states: {}, editing } })
  flushSync()
  const tiles = [...target.querySelectorAll<HTMLElement>('.ez-tile')]
  const res = {
    labels: tiles.map((t) => t.getAttribute('aria-label')),
    text: target.textContent ?? '',
    spans: tiles.map((t) => t.style.getPropertyValue('--ms')),
  }
  unmount(app)
  return res
}

test('link tiles show a status dot only when they have a check', () => {
  setWidth(1024)
  const target = document.createElement('div')
  const p: Page = {
    name: 'p',
    groups: [{ name: '', showTitle: false, tiles: [tile('plain'), tile('watched', { check: true })] }],
  }
  const states = { watched: { id: 'watched', status: 'error', values: [], updated: 1 } } as never
  const app = mount(Grid, { target, props: { page: p, states } })
  flushSync()
  const dots = (label: string) =>
    target.querySelector(`.ez-tile[aria-label="${label}"]`)?.querySelectorAll('.dot').length ?? -1
  expect(dots('plain')).toBe(0)
  expect(dots('watched')).toBe(1)
  expect(target.querySelector('.ez-tile[aria-label="watched"] .dot.error')).not.toBeNull()
  unmount(app)
})

test('phone: hidden tiles are not rendered', () => {
  expect(render(440, false).labels).toEqual(['shown'])
})

test('phone edit mode: hidden tiles render with a hint', () => {
  const r = render(440, true)
  expect(r.labels).toEqual(['shown', 'gone'])
  expect(r.text).toContain(S5.hiddenOnPhone)
})

test('phone: showHidden renders hidden tiles without the hint', () => {
  setWidth(440)
  const target = document.createElement('div')
  const app = mount(Grid, { target, props: { page, states: {}, showHidden: true } })
  flushSync()
  expect([...target.querySelectorAll('.ez-tile')].map((t) => t.getAttribute('aria-label'))).toEqual(['shown', 'gone'])
  expect(target.textContent).not.toContain(S5.hiddenOnPhone)
  unmount(app)
})

test('desktop: mobile.hide has no effect', () => {
  const r = render(1280, false)
  expect(r.labels).toEqual(['shown', 'gone'])
  expect(r.text).not.toContain(S5.hiddenOnPhone)
})

test('tiles carry their phone span', () => {
  expect(render(440, false).spans).toEqual(['3'])
})

function clickGrid(editing: boolean, selector: string) {
  setWidth(1280)
  const target = document.createElement('div')
  document.body.appendChild(target)
  const opened: string[] = []
  const p: Page = { name: 'p', groups: [{ name: '', showTitle: false, tiles: [tile('a', { href: 'https://a.example' })] }] }
  const app = mount(Grid, { target, props: { page: p, states: {}, editing, ondetail: (id: string) => opened.push(id) } })
  flushSync()
  target.querySelector<HTMLElement>(selector)!.click()
  unmount(app)
  target.remove()
  return opened
}

test('view mode: a click on the tile body opens the detail view', () => {
  expect(clickGrid(false, '.ez-tile-body')).toEqual(['a'])
})

test('view mode: the title link keeps opening the service, not the detail', () => {
  expect(clickGrid(false, '.ez-tile-header a')).toEqual([])
})

test('edit mode: no detail view', () => {
  expect(clickGrid(true, '.ez-tile')).toEqual([])
})

test('edit mode: a discovered tile shows its source object and Pin, no edit handles', () => {
  setWidth(1024)
  const pinned: string[] = []
  const p: Page = {
    name: 'p',
    groups: [{ name: 'Discovered', showTitle: true, tiles: [tile('file'), tile('docker.z2m', { discovered: 'container z2m' })] }],
  }
  const target = document.createElement('div')
  const app = mount(Grid, { target, props: { page: p, states: {}, editing: true, onpin: (id: string) => pinned.push(id) } })
  flushSync()
  const [fileTile, disc] = [...target.querySelectorAll<HTMLElement>('.ez-tile')]
  expect(fileTile.querySelector('.handle.drag')).not.toBeNull()
  expect(fileTile.querySelector('.disc')).toBeNull()
  expect(disc.querySelector('.handle')).toBeNull()
  expect(disc.querySelector('.marker')?.textContent).toContain('container z2m')
  disc.querySelector<HTMLButtonElement>('.pin')!.click()
  expect(pinned).toEqual(['docker.z2m'])
  unmount(app)
})
