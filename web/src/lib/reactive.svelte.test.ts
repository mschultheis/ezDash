// *.svelte.test.ts: runes ($effect.root) are available here.
import { afterEach, expect, test, vi } from 'vitest'
import { flushSync } from 'svelte'

const getRange = vi.fn(async (_id: string, range: string) => ({ labels: [range], units: [''], data: [[1], [2]] }))
vi.mock('./api', () => ({ getRange: (...a: [string, string]) => getRange(...a) }))

import { useRange } from './reactive.svelte'
import type { TileDef } from './types'

const tile = { id: 't', widget: 'timeseries', range: 0 } as TileDef

afterEach(() => getRange.mockClear())

test('useRange: a selectable range reloads at once with the new range', async () => {
  let range = $state('6h')
  let r: ReturnType<typeof useRange> | undefined
  const stop = $effect.root(() => {
    r = useRange(tile, () => 0, () => range)
  })
  flushSync()
  expect(getRange.mock.calls.map((c) => c[1])).toEqual(['6h'])
  await vi.waitFor(() => expect(r!.data?.labels).toEqual(['6h']))
  range = '168h'
  flushSync()
  expect(getRange.mock.calls.map((c) => c[1])).toEqual(['6h', '168h'])
  // the old range's graph is dropped at once
  expect(r!.data).toBeNull()
  await vi.waitFor(() => expect(r!.data?.labels).toEqual(['168h']))
  stop()
})

test('useRange: without a range getter it loads the tile range', () => {
  const stop = $effect.root(() => {
    useRange(tile, () => 0)
  })
  flushSync()
  expect(getRange.mock.calls.map((c) => c[1])).toEqual(['6h'])
  stop()
})
