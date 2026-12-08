import { afterEach, expect, test, vi } from 'vitest'
import { useScrolled, watchScroll } from './scroll.svelte'

function scrollTo(y: number) {
  Object.defineProperty(window, 'scrollY', { value: y, configurable: true })
  window.dispatchEvent(new Event('scroll'))
}

afterEach(() => {
  scrollTo(0)
  vi.restoreAllMocks()
})

test('useScrolled: past the threshold after a scroll event', () => {
  const s = useScrolled()
  scrollTo(30)
  expect(s.scrolled).toBe(true)
  scrollTo(0)
  expect(s.scrolled).toBe(false)
})

test('useScrolled: custom threshold', () => {
  const s = useScrolled(50)
  scrollTo(30)
  expect(s.scrolled).toBe(false)
  scrollTo(51)
  expect(s.scrolled).toBe(true)
})

test('watchScroll: one callback per animation frame, passive listener, cleanup', () => {
  const frames: FrameRequestCallback[] = []
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => frames.push(cb))
  const cancel = vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {})
  const add = vi.spyOn(window, 'addEventListener')
  const cb = vi.fn()
  const stop = watchScroll(cb)
  expect(add).toHaveBeenCalledWith('scroll', expect.any(Function), { passive: true })
  scrollTo(10)
  scrollTo(20)
  scrollTo(30)
  expect(cb).not.toHaveBeenCalled()
  expect(frames).toHaveLength(1)
  frames.shift()!(0)
  expect(cb).toHaveBeenCalledTimes(1)
  scrollTo(40)
  expect(frames).toHaveLength(1)
  stop()
  expect(cancel).toHaveBeenCalledTimes(1)
  frames.length = 0
  scrollTo(50)
  expect(frames).toHaveLength(0)
  expect(cb).toHaveBeenCalledTimes(1)
})
