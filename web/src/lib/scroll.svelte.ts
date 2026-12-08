// Scroll state for the shrinking header on phones.
import { untrack } from 'svelte'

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

/** Scroll position at or below which a slim header grows back. */
export const LEAVE_AT = 4

/**
 * Hysteresis for the shrinking header: become slim past `enter` px, grow back
 * only at or below LEAVE_AT. Never become slim unless the scrollable range
 * (`scrollHeight - innerHeight`) exceeds the header's height loss + `enter`,
 * otherwise the shorter page would clamp scrollY back and the header would flicker.
 */
export function nextScrolled(prev: boolean, scrollY: number, scrollRange: number, loss: number, enter = 24): boolean {
  if (prev) return scrollY > LEAVE_AT
  return scrollY > enter && scrollRange > loss + enter
}

/**
 * `scrolled` turns true once the page is scrolled more than `threshold` px and
 * false again near the top (see nextScrolled); `loss` returns the height the
 * header gives up when slim. Updates at most once per frame. Call during
 * component init (uses $effect).
 */
export function useScrolled(threshold = 24, loss: () => number = () => 0): { readonly scrolled: boolean } {
  let scrolled = $state(false)
  const check = () => {
    const range = document.documentElement.scrollHeight - window.innerHeight
    scrolled = nextScrolled(scrolled, window.scrollY, range, loss(), threshold)
  }
  // Subscribe once; the initial check must not make the effect depend on state.
  $effect(() => {
    untrack(check)
    return watchScroll(check)
  })
  return {
    get scrolled() {
      return scrolled
    },
  }
}
