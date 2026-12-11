import { describe, expect, it } from 'vitest'
import { flushSync, mount, unmount } from 'svelte'
import Login from './Login.svelte'
import { S4 } from '../lib/strings_m4'

function render(props: Record<string, unknown>): { html: string; href: string | null; inputs: number } {
  const target = document.createElement('div')
  const app = mount(Login, { target, props: { loginEnabled: false, onsuccess: () => {}, ...props } })
  flushSync()
  const out = {
    html: target.textContent ?? '',
    href: target.querySelector('a.oidc')?.getAttribute('href') ?? null,
    inputs: target.querySelectorAll('input').length,
  }
  unmount(app)
  return out
}

describe('Login OIDC button', () => {
  it('shows only the OIDC button when OIDC is the sole method', () => {
    const r = render({ oidcEnabled: true, oidcLabel: 'authentik' })
    expect(r.href).toBe('/api/auth/oidc/login')
    expect(r.html).toContain(S4.oidcButton('authentik'))
    expect(r.inputs).toBe(0)
    expect(r.html).not.toContain(S4.proxyOnly)
  })

  it('combines with the built-in login', () => {
    const r = render({ oidcEnabled: true, loginEnabled: true })
    expect(r.href).toBe('/api/auth/oidc/login')
    expect(r.inputs).toBe(2)
  })

  it('falls back to the proxy hint without any method', () => {
    const r = render({})
    expect(r.href).toBeNull()
    expect(r.html).toContain(S4.proxyOnly)
  })
})
