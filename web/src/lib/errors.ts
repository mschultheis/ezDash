// Error class labels and default hints of a failing tile. The class ids come
// from the server (internal/source/errors.go); the texts live in
// web/messages/<locale>.json as error_class_<class> and error_hint_<class>.
import { m } from './i18n'
import type { TileState } from './types'

type Msgs = Record<string, (() => string) | undefined>

/** Translated label of an error class; empty for an unknown class. */
export function errorClassLabel(cls: string | undefined): string {
  return cls ? ((m as unknown as Msgs)[`error_class_${cls}`]?.() ?? '') : ''
}

/** The tile's own hint, else the translated default hint of its error class. */
export function errorHint(st: Pick<TileState, 'error_class' | 'hint'> | undefined): string {
  if (!st?.error_class) return ''
  return st.hint || ((m as unknown as Msgs)[`error_hint_${st.error_class}`]?.() ?? '')
}
