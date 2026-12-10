import { afterEach, beforeEach, expect, test } from 'vitest'
import { flushSync, mount, unmount } from 'svelte'
import LinkWidget from './LinkWidget.svelte'
import type { TileDef } from '../../lib/types'

const tile: TileDef = {
  id: 'jf',
  title: 'Jellyfin',
  icon: '',
  href: 'https://jellyfin.home.example',
  widget: 'link',
  w: 2,
  h: 1,
  sparkline: false,
  range: 0,
  series: [],
  values: [],
  mobile: null,
  keywords: [],
}

let target: HTMLElement
beforeEach(() => {
  target = document.createElement('div')
  document.body.appendChild(target)
})
afterEach(() => target.remove())

test('shows the description as a subtitle', () => {
  const app = mount(LinkWidget, { target, props: { tile: { ...tile, description: 'Movies' } } })
  flushSync()
  expect(target.querySelector('.desc')?.textContent).toBe('Movies')
  expect(target.querySelector('.host')?.textContent).toBe('jellyfin.home.example')
  unmount(app)
})

test('no subtitle without description', () => {
  const app = mount(LinkWidget, { target, props: { tile } })
  flushSync()
  expect(target.querySelector('.desc')).toBeNull()
  unmount(app)
})
