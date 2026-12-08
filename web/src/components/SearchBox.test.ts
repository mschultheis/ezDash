import { expect, test } from 'vitest'
import source from './SearchBox.svelte?raw'

test('SearchBox hides the native search clear button (only our ✕ shows)', () => {
  const css = source.slice(source.indexOf('<style>'))
  expect(css).toMatch(/::-webkit-search-cancel-button\s*\{[^}]*-webkit-appearance:\s*none[^}]*display:\s*none/)
})
