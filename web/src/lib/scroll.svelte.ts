// Scroll state for the shrinking header on phones.
import { createSubscriber } from 'svelte/reactivity'

/**
 * Calls `cb` at most once per animation frame while the window scrolls
 * (passive listener). Returns the cleanup.
 */
export function watchScroll(cb: () => void): () => void {
  let frame = 0
  const onScroll = () => {
    if (frame) return
    frame = requestAnimationFrame(() => {
      frame = 0
      cb()
    })
  }
  window.addEventListener('scroll', onScroll, { passive: true })
  return () => {
    window.removeEventListener('scroll', onScroll)
    if (frame) cancelAnimationFrame(frame)
    frame = 0
  }
}

/**
 * `scrolled` is true once the page is scrolled more than `threshold` px.
 * Read in a template or effect, it updates at most once per frame; the
 * listener exists only while something reads it.
 */
export function useScrolled(threshold = 24): { readonly scrolled: boolean } {
  const subscribe = createSubscriber((update) => watchScroll(update))
  return {
    get scrolled() {
      subscribe()
      return window.scrollY > threshold
    },
  }
}
