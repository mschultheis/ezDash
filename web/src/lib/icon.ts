/**
 * Text shown in a tile's icon box: the icon itself if it is 1–2 characters or
 * contains an emoji, otherwise the first letter of the title. Named icon sets
 * come later.
 */
export function iconText(icon: string, title: string): string {
  const i = (icon ?? '').trim()
  if (i && ([...i].length <= 2 || /\p{Extended_Pictographic}/u.test(i))) return i
  const first = [...(title ?? '').trim()][0]
  return first ? first.toLocaleUpperCase() : '·'
}
