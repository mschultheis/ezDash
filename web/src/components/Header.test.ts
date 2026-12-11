import { beforeAll, describe, expect, it, vi } from 'vitest'
import { flushSync, mount, unmount } from 'svelte'
import Header from './Header.svelte'
import type { Me } from '../lib/types'

beforeAll(() => {
  // jsdom has no ResizeObserver; the header only uses it for the sticky height.
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
})

function userMenuButton(method: Me['method']): boolean {
  const target = document.createElement('div')
  const me: Me = { user: 'alice', role: 'viewer', method, csrf: 't', authConfigured: true, loginEnabled: false }
  const app = mount(Header, { target, props: { title: 'Home', states: [], conn: 'live', lastEvent: 0, me, onlogout: () => {} } })
  flushSync()
  const has = !!target.querySelector('.um button[aria-haspopup="menu"]')
  unmount(app)
  return has
}

describe('Header user menu', () => {
  it('offers sign-out for login and OIDC sessions only', () => {
    expect(userMenuButton('login')).toBe(true)
    expect(userMenuButton('oidc')).toBe(true)
    expect(userMenuButton('proxy')).toBe(false) // the proxy owns the session
    expect(userMenuButton('kiosk')).toBe(false)
  })
})
