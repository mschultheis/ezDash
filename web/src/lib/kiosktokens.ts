// Client of the kiosk token API (/api/editor/kiosk-tokens, role editor).
// The plaintext token is only ever returned by createKioskToken; callers keep
// it in component state and must never log or persist it.
import { ApiError, apiSend } from './auth'
import { S5 } from './strings_m5'
import type { Kiosk } from './types'

export interface KioskToken {
  id: string
  name: string
  profile: string
  created: string
}

const URL = '/api/editor/kiosk-tokens'

export const listKioskTokens = (): Promise<KioskToken[]> => apiSend<KioskToken[]>('GET', URL)

export const createKioskToken = (name: string, profile: string): Promise<KioskToken & { token: string }> =>
  apiSend<KioskToken & { token: string }>('POST', URL, { name, profile })

export const revokeKioskToken = (id: string): Promise<void> => apiSend<void>('DELETE', `${URL}/${encodeURIComponent(id)}`)

/** The kiosk address with the token in the fragment (never sent to a server). */
export function kioskURL(origin: string, profile: string, token: string): string {
  return `${origin}/kiosk/${profile}#token=${token}`
}

/** German message for a failed kiosk token request; never includes server text. */
export function kioskTokenError(e: unknown): string {
  if (e instanceof ApiError) {
    switch (e.status) {
      case 400:
        return S5.tokenBadName
      case 404:
        return S5.tokenDisabled
      case 409:
        return S5.tokenLimit
      case 422:
        return S5.tokenUnknownProfile
      case 503:
        return S5.tokenConfigUnavailable
    }
  }
  return S5.tokenFailed
}

/**
 * Revokes a token and always reloads the list afterwards, so a token that is
 * already gone (404) disappears from the list. A 404 here means "not found",
 * not "kiosk tokens disabled".
 */
export async function revokeAndReload(id: string): Promise<{ tokens: KioskToken[] | null; error: string | null }> {
  let error: string | null = null
  try {
    await revokeKioskToken(id)
  } catch (e) {
    error = e instanceof ApiError && e.status === 404 ? S5.tokenNotFound : kioskTokenError(e)
  }
  try {
    return { tokens: await listKioskTokens(), error }
  } catch (e) {
    return { tokens: null, error: error ?? kioskTokenError(e) }
  }
}

/** True if the token's profile is no longer configured under kiosks:. */
export function missingProfile(t: KioskToken, kiosks: Record<string, Kiosk>): boolean {
  return !Object.hasOwn(kiosks, t.profile)
}
