import { expect, test } from 'vitest'
import { RANGES, apiRange, defaultRange, hasGraph, openDetailFromTap } from './detail'
import type { TileDef } from './types'

function tile(p: Partial<TileDef> = {}): TileDef {
  return {
    id: 't',
    title: 't',
    icon: '',
    href: '',
    widget: 'stat',
    w: 2,
    h: 2,
    sparkline: false,
    range: 0,
    series: [],
    values: [],
    mobile: null,
    keywords: [],
    ...p,
  }
}

test('RANGES lists the picker ranges', () => {
  expect(RANGES).toEqual(['1h', '6h', '24h', '7d', '30d'])
})

test('apiRange maps days to hours, keeps hour ranges', () => {
  expect(apiRange('1h')).toBe('1h')
  expect(apiRange('6h')).toBe('6h')
  expect(apiRange('24h')).toBe('24h')
  expect(apiRange('7d')).toBe('168h')
  expect(apiRange('30d')).toBe('720h')
})

test('hasGraph: timeseries and sparkline tiles only (as the range API)', () => {
  const values = [{ label: 'CPU', unit: '%' }]
  const series = [{ label: 'in', unit: 'B/s' }]
  expect(hasGraph(tile({ widget: 'stat', sparkline: true, values }))).toBe(true)
  expect(hasGraph(tile({ widget: 'stat', sparkline: false, values }))).toBe(false)
  expect(hasGraph(tile({ widget: 'stat', sparkline: true, values: [] }))).toBe(false)
  expect(hasGraph(tile({ widget: 'list', sparkline: true, values }))).toBe(true)
  expect(hasGraph(tile({ widget: 'timeseries', series }))).toBe(true)
  expect(hasGraph(tile({ widget: 'timeseries', series: [] }))).toBe(false)
  expect(hasGraph(tile({ widget: 'link' }))).toBe(false)
  expect(hasGraph(tile({ widget: 'status' }))).toBe(false)
})

test('defaultRange: tile range when it is in the list, else 6h', () => {
  expect(defaultRange(tile({ range: 3600 }))).toBe('1h')
  expect(defaultRange(tile({ range: 86400 }))).toBe('24h')
  expect(defaultRange(tile({ range: 7 * 86400 }))).toBe('7d')
  expect(defaultRange(tile({ range: 30 * 86400 }))).toBe('30d')
  expect(defaultRange(tile({ range: 0 }))).toBe('6h')
  expect(defaultRange(tile({ range: 1800 }))).toBe('6h')
})

test('openDetailFromTap: links, buttons and [data-no-detail] keep their own action', () => {
  const root = document.createElement('section')
  root.innerHTML = `
    <a href="#"><span class="in-link">x</span></a>
    <button type="button"><i class="in-btn"></i></button>
    <div data-no-detail><span class="in-nd">y</span></div>
    <div class="plain"><span class="deep">z</span></div>`
  expect(openDetailFromTap(root.querySelector('a')!)).toBe(false)
  expect(openDetailFromTap(root.querySelector('.in-link')!)).toBe(false)
  expect(openDetailFromTap(root.querySelector('.in-btn')!)).toBe(false)
  expect(openDetailFromTap(root.querySelector('.in-nd')!)).toBe(false)
  expect(openDetailFromTap(root.querySelector('.plain')!)).toBe(true)
  expect(openDetailFromTap(root.querySelector('.deep')!)).toBe(true)
})
