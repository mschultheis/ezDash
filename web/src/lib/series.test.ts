import { expect, test } from 'vitest'
import { chartModel, lastValue } from './series'

const bindings = [
  { label: 'rx', unit: 'B/s' },
  { label: 'tx', unit: 'B/s' },
]

test('before load: columns are the bindings, not empty', () => {
  const m = chartModel(null, bindings)
  expect(m.columns.map((c) => c.label)).toEqual(['rx', 'tx'])
  expect(m.data).toEqual([[], [], []])
  expect(m.perBinding).toBe(true)
  expect(m.empty).toBe(false)
})

test('multi-series result: one column per returned series, labels from the result', () => {
  const m = chartModel(
    {
      labels: ['rx dev=eth0', 'rx dev=eth1', 'tx'],
      units: ['B/s', 'B/s', 'B/s'],
      data: [
        [0, 15, 30],
        [1, 2, null],
        [null, 5, 6],
        [7, null, null],
      ],
    },
    bindings,
  )
  expect(m.columns).toEqual([
    { label: 'rx dev=eth0', unit: 'B/s', last: 2 },
    { label: 'rx dev=eth1', unit: 'B/s', last: 6 },
    { label: 'tx', unit: 'B/s', last: 7 },
  ])
  expect(m.data.length).toBe(4)
  expect(m.perBinding).toBe(false)
  expect(m.empty).toBe(false)
})

test('empty result (no timestamps) is empty', () => {
  const m = chartModel({ labels: ['rx', 'tx'], units: ['B/s', 'B/s'], data: [[], [], []] }, bindings)
  expect(m.columns.map((c) => c.label)).toEqual(['rx', 'tx'])
  expect(m.perBinding).toBe(true)
  expect(m.empty).toBe(true)
})

test('result with only nulls is empty; bare [[]] too', () => {
  const m = chartModel({ labels: ['rx', 'tx'], units: ['', ''], data: [[0], [null], [null]] }, bindings)
  expect(m.empty).toBe(true)
  const z = chartModel({ labels: [], units: [], data: [[]] }, bindings)
  expect(z.columns).toEqual([])
  expect(z.data).toEqual([[]])
  expect(z.empty).toBe(true)
})

test('lastValue skips trailing nulls', () => {
  expect(lastValue([1, 2, null])).toBe(2)
  expect(lastValue([null])).toBe(null)
  expect(lastValue(undefined)).toBe(null)
})
