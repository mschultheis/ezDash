// Client of the kiosk token API (/api/editor/kiosk-tokens, role editor).
// The plaintext token is only ever returned by createKioskToken; callers keep
// it in component state and must never log or persist it.
import { ApiError, apiSend } from './auth'
import { S5 } from './strings_m5'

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
