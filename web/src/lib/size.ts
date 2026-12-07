/** Column span on narrow screens: tiles at least 3 wide take the full row (2). */
export function mobileSpan(w: number): 1 | 2 {
  return w >= 3 ? 2 : 1
}
