import { describe, expect, it } from 'vitest'
import { flushSync, mount, unmount } from 'svelte'
import Banner from './Banner.svelte'
import { S } from '../lib/strings'

function render(props: Record<string, unknown>): string {
  const target = document.createElement('div')
  const app = mount(Banner, { target, props: { noAuth: false, configError: 'boom', ...props } })
  flushSync()
  const text = target.textContent ?? ''
  unmount(app)
  return text
}

describe('Banner config error', () => {
  it('says the last valid config stays active when there is one', () => {
    const text = render({ hasValidConfig: true })
    expect(text).toContain(S.configError)
    expect(text).toContain('boom')
  })

  it('does not claim a last valid config when none was ever loaded', () => {
    const text = render({ hasValidConfig: false })
    expect(text).toContain(S.configErrorNoConfig)
    expect(text).not.toContain(S.configError)
    expect(text).toContain('boom')
  })
})

describe('Banner theme error', () => {
  it('shows the theme error only when set', () => {
    expect(render({ configError: null, themeError: 'kaputt' })).toContain('Theme-Fehler: kaputt')
    expect(render({ configError: null })).not.toContain('Theme-Fehler')
  })
})
