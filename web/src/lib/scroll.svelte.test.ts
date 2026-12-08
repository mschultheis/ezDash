// *.svelte.test.ts: runes ($effect.root) are available here.
import { afterEach, expect, test, vi } from 'vitest'
import { flushSync } from 'svelte'
import { nextScrolled, useScrolled, watchScroll } from './scroll.svelte'

function setScroll(y: number, scrollHeight = 2000) {
  Object.defineProperty(window, 'scrollY', { value: y, configurable: true })
  Object.defineProperty(document.documentElement, 'scrollHeight', { value: scrollHeight, configurable: true })
  window.dispatchEvent(new Event('scroll'))
}

afterEach(() => {
  setScroll(0)
  vi.restoreAllMocks()
})

test('nextScrolled: hysteresis between entering and leaving', () => {
  const range = 2000
  const loss = 60
  expect(nextScrolled(false, 24, range, loss)).toBe(false)
  expect(nextScrolled(false, 25, range, loss)).toBe(true)
  expect(nextScrolled(true, 10, range, loss)).toBe(true)
  expect(nextScrolled(true, 5, range, loss)).toBe(true)
  expect(nextScrolled(true, 4, range, loss)).toBe(false)
  expect(nextScrolled(false, 10, range, loss)).toBe(false)
})

test('nextScrolled: never enters when the page cannot absorb the height loss', () => {
  expect(nextScrolled(false, 50, 83, 60)).toBe(false)
  expect(nextScrolled(false, 50, 84, 60)).toBe(false)
  expect(nextScrolled(false, 50, 85, 60)).toBe(true)
})

test('useScrolled: value changes are observed through an effect, once per frame', () => {
  const frames: FrameRequestCallback[] = []
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => frames.push(cb))
  vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {})
  const runFrame = () => frames.splice(0).forEach((f) => f(0))
  const seen: boolean[] = []
  const stop = $effect.root(() => {
    const s = useScrolled(24, () => 60)
    $effect(() => {
      seen.push(s.scrolled)
    })
  })
  flushSync()
  expect(seen).toEqual([false])
  setScroll(30)
  flushSync()
  expect(seen).toEqual([false]) // throttled: nothing until the frame
  runFrame()
  flushSync()
  expect(seen).toEqual([false, true])
  setScroll(10)
  runFrame()
  flushSync()
  expect(seen).toEqual([false, true]) // hysteresis: still slim, no extra notification
  setScroll(2)
  runFrame()
  flushSync()
  expect(seen).toEqual([false, true, false])
  stop()
  setScroll(40)
  expect(frames).toHaveLength(0)
})

test('watchScroll: one callback per animation frame, passive listener, cleanup', () => {
  const frames: FrameRequestCallback[] = []
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => frames.push(cb))
  const cancel = vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {})
  const add = vi.spyOn(window, 'addEventListener')
  const cb = vi.fn()
  const stop = watchScroll(cb)
  expect(add).toHaveBeenCalledWith('scroll', expect.any(Function), { passive: true })
  setScroll(10)
  setScroll(20)
  setScroll(30)
  expect(cb).not.toHaveBeenCalled()
  expect(frames).toHaveLength(1)
  frames.shift()!(0)
  expect(cb).toHaveBeenCalledTimes(1)
  setScroll(40)
  expect(frames).toHaveLength(1)
  stop()
  expect(cancel).toHaveBeenCalledTimes(1)
  frames.length = 0
  setScroll(50)
  expect(frames).toHaveLength(0)
  expect(cb).toHaveBeenCalledTimes(1)
})
