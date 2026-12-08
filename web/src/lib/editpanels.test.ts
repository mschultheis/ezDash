import { afterEach, expect, test, vi } from 'vitest'
import { confirmDone, panels } from './editpanels.svelte'

afterEach(() => {
  panels.fileDirty = false
})

test('confirmDone: clean state never asks', () => {
  const ask = vi.fn(() => false)
  expect(confirmDone(ask)).toBe(true)
  expect(ask).not.toHaveBeenCalled()
})

test('confirmDone: dirty file asks and respects the answer', () => {
  panels.fileDirty = true
  expect(confirmDone(() => false)).toBe(false)
  expect(confirmDone(() => true)).toBe(true)
})
