import { describe, expect, it } from 'vitest'
import { errorClassLabel, errorHint } from './errors'

describe('error hints', () => {
  it('prefers the tile hint over the default', () => {
    expect(errorHint({ error_class: 'forbidden', hint: 'needs read' })).toBe('needs read')
  })
  it('falls back to the translated default hint', () => {
    expect(errorHint({ error_class: 'tls' })).toContain('insecure_tls')
  })
  it('is empty without or with an unknown class', () => {
    expect(errorHint({})).toBe('')
    expect(errorHint({ error_class: 'nope' })).toBe('')
    expect(errorClassLabel('nope')).toBe('')
    expect(errorClassLabel('auth')).not.toBe('')
  })
})
