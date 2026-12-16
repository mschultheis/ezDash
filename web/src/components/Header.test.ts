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

describe('Header problem summary', () => {
  const st = (id: string, status: 'ok' | 'warn' | 'error') => ({ id, status, updated: 0, stale: false, values: [] })

  function render(states: ReturnType<typeof st>[], onproblems?: () => void, problemsOpen = false) {
    const target = document.createElement('div')
    const app = mount(Header, { target, props: { title: 'Home', states, conn: 'live', lastEvent: 0, onproblems, problemsOpen } })
    flushSync()
    return { target, app }
  }

  it('is a button with errors or warnings and calls onproblems', () => {
    const onproblems = vi.fn()
    const { target, app } = render([st('a', 'error'), st('b', 'warn'), st('c', 'ok')], onproblems)
    const btn = target.querySelector<HTMLButtonElement>('button.problems')
    expect(btn).not.toBeNull()
    expect(btn!.getAttribute('aria-pressed')).toBe('false')
    btn!.click()
    expect(onproblems).toHaveBeenCalledOnce()
    unmount(app)
  })

  it('stays plain text when all is fine or without a handler', () => {
    let r = render([st('a', 'ok')], () => {})
    expect(r.target.querySelector('button.problems')).toBeNull()
    unmount(r.app)
    r = render([st('a', 'error')])
    expect(r.target.querySelector('button.problems')).toBeNull()
    unmount(r.app)
  })

  it('stays a pressed button while the list is open, even with no problems left', () => {
    const { target, app } = render([st('a', 'ok')], () => {}, true)
    expect(target.querySelector('button.problems')?.getAttribute('aria-pressed')).toBe('true')
    unmount(app)
  })
})
