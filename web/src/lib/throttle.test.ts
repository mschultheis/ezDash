import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { Throttled } from './throttle'

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

test('first trigger runs immediately, later ones at most every 15 s', () => {
  const run = vi.fn()
  const t = new Throttled(run, 15000)
  t.trigger()
  expect(run).toHaveBeenCalledTimes(1)
  vi.advanceTimersByTime(5000)
  t.trigger()
  t.trigger()
  expect(run).toHaveBeenCalledTimes(1)
  vi.advanceTimersByTime(9999)
  expect(run).toHaveBeenCalledTimes(1)
  vi.advanceTimersByTime(1)
  expect(run).toHaveBeenCalledTimes(2) // one trailing run
  vi.advanceTimersByTime(60000)
  expect(run).toHaveBeenCalledTimes(2)
  t.trigger()
  expect(run).toHaveBeenCalledTimes(3)
})

test('a new run aborts the previous signal', () => {
  const signals: AbortSignal[] = []
  const t = new Throttled((s) => void signals.push(s), 10)
  t.trigger()
  vi.advanceTimersByTime(10)
  t.trigger()
  expect(signals).toHaveLength(2)
  expect(signals[0].aborted).toBe(true)
  expect(signals[1].aborted).toBe(false)
})

test('dispose aborts and cancels the pending run', () => {
  const signals: AbortSignal[] = []
  const t = new Throttled((s) => void signals.push(s), 15000)
  t.trigger()
  t.trigger()
  t.dispose()
  expect(signals[0].aborted).toBe(true)
  vi.advanceTimersByTime(60000)
  t.trigger()
  expect(signals).toHaveLength(1)
})
