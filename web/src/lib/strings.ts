// All user-visible UI text (German in M1) lives here so i18n can replace it later.
import type { Status } from './types'

export const S = {
  allOk: 'alles ok',
  warnings: (n: number) => (n === 1 ? '1 Warnung' : `${n} Warnungen`),
  errors: (n: number) => (n === 1 ? '1 Störung' : `${n} Störungen`),
  live: 'live',
  reconnecting: 'verbinde neu…',
  connecting: 'verbinde…',
  noAuth: 'Keine Anmeldung eingerichtet – jeder im Netz kann dieses Dashboard sehen.',
  configError: 'Konfigurationsfehler – die letzte gültige Konfiguration bleibt aktiv:',
  configErrorNoConfig: 'Konfigurationsfehler – Dashboard kann nicht geladen werden:',
  loadError: 'Dashboard konnte nicht geladen werden:',
  loading: 'lade…',
  noData: 'keine Daten',
  pages: 'Seiten',
  status: {
    ok: 'ok',
    warn: 'Warnung',
    error: 'Störung',
    unknown: 'unbekannt',
  } satisfies Record<Status, string>,
  reachable: 'erreichbar',
  unreachable: 'nicht erreichbar',
  unknownWidget: (w: string) => `unbekanntes Widget „${w}“`,
  moreRows: (n: number) => `+${n} weitere`,
  openLink: (title: string) => `${title} öffnen`,
}

/** "vor 3 s", "vor 4 min", "vor 2 h", "vor 3 d" for an age in milliseconds. */
export function ago(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000))
  if (s < 60) return `vor ${s} s`
  const m = Math.floor(s / 60)
  if (m < 60) return `vor ${m} min`
  const h = Math.floor(m / 60)
  if (h < 48) return `vor ${h} h`
  return `vor ${Math.floor(h / 24)} d`
}
