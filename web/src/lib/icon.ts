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

/**
 * `named` for icon names served at /api/icons/<name> (lowercase letters,
 * digits and dashes, 3 to 64 characters; internal/icons has the same rule),
 * `text` for characters/emoji.
 */
export function iconKind(icon: string): 'text' | 'named' {
  const i = (icon ?? '').trim()
  return i.length > 2 && /^[a-z0-9][a-z0-9-]{0,63}$/.test(i) ? 'named' : 'text'
}
