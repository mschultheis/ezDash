import { expect, test } from 'vitest'
import { iconKind, iconText } from './icon'

test('short text icons are shown', () => {
  expect(iconText('⇅', 'WAN')).toBe('⇅')
  expect(iconText('A', 'Argo')).toBe('A')
  expect(iconText('NA', 'NAS')).toBe('NA')
})
test('emoji icons are shown, even multi code point', () => {
  expect(iconText('🏠', 'Home')).toBe('🏠')
  expect(iconText('👩‍💻', 'Dev')).toBe('👩‍💻')
})
test('named icons fall back to the title initial', () => {
  expect(iconText('github', 'ezDash')).toBe('E')
  expect(iconText('', 'nas')).toBe('N')
})
test('empty title gets a placeholder', () => expect(iconText('', '')).toBe('·'))

test('iconKind tells characters from icon names', () => {
  expect(iconKind('🙂')).toBe('text')
  expect(iconKind('jellyfin')).toBe('named')
  expect(iconKind('ab')).toBe('text')
  expect(iconKind('')).toBe('text')
  expect(iconKind('Jellyfin')).toBe('text')
  expect(iconKind('../x')).toBe('text')
  expect(iconKind('a'.repeat(64))).toBe('named')
  expect(iconKind('a'.repeat(65))).toBe('text')
  expect(iconKind('argo-cd')).toBe('named')
})
