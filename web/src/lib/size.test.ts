import { describe, expect, test } from 'vitest'
import { COMPACT_MAX, mobileLayout } from './size'
import type { TileDef } from './types'

function tile(p: Partial<TileDef>): TileDef {
  return {
    id: 't',
    title: 'T',
    icon: '',
    href: '',
    widget: 'stat',
    w: 1,
    h: 1,
    sparkline: false,
    range: 0,
    series: [],
    values: [{ label: 'CPU', unit: '%' }],
    mobile: null,
    keywords: [],
    ...p,
  }
}

test('COMPACT_MAX matches the CSS breakpoint', () => {
  expect(COMPACT_MAX).toBe(699.98)
})

describe('mobileLayout', () => {
  test('small single-value stat shares a row in threes when wide enough', () => {
    expect(mobileLayout(tile({}), 440)).toEqual({ span: 2, rows: 1, hide: false })
    expect(mobileLayout(tile({}), 390)).toEqual({ span: 2, rows: 1, hide: false })
    expect(mobileLayout(tile({}), 360).span).toBe(2)
    expect(mobileLayout(tile({}), 340).span).toBe(3)
  })

  test('stat 2x1 takes half a row', () => {
    expect(mobileLayout(tile({ w: 2 }), 440)).toEqual({ span: 3, rows: 1, hide: false })
  })

  test('stat with two values or a sparkline is no small stat', () => {
    const two = tile({ values: [{ label: 'a', unit: '' }, { label: 'b', unit: '' }] })
    expect(mobileLayout(two, 440).span).toBe(3)
    expect(mobileLayout(tile({ sparkline: true, h: 2 }), 440)).toEqual({ span: 3, rows: 1, hide: false })
  })

  test('wide tiles take the full row, heights are capped', () => {
    expect(mobileLayout(tile({ widget: 'timeseries', w: 4, h: 3 }), 440)).toEqual({ span: 6, rows: 2, hide: false })
    expect(mobileLayout(tile({ widget: 'timeseries', w: 2, h: 1 }), 440)).toEqual({ span: 3, rows: 1, hide: false })
    expect(mobileLayout(tile({ widget: 'list', w: 2, h: 4 }), 440)).toEqual({ span: 3, rows: 3, hide: false })
    expect(mobileLayout(tile({ widget: 'status', w: 3, h: 2 }), 440)).toEqual({ span: 6, rows: 1, hide: false })
    expect(mobileLayout(tile({ widget: 'stat', w: 2, h: 3 }), 440).rows).toBe(1)
  })

  test('link 1x1 takes half a row', () => {
    expect(mobileLayout(tile({ widget: 'link', values: [] }), 440)).toEqual({ span: 3, rows: 1, hide: false })
  })

  test('explicit mobile size wins', () => {
    const t = tile({ widget: 'timeseries', w: 2, h: 3, mobile: { w: 6, h: 1, hide: false } })
    expect(mobileLayout(t, 440)).toEqual({ span: 6, rows: 1, hide: false })
  })

  test('mobile hide', () => {
    expect(mobileLayout(tile({ mobile: { w: 0, h: 0, hide: true } }), 440).hide).toBe(true)
  })
})
