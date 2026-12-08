// UI text of the M5 features (German); see strings_m4.ts for the pattern.
export const S5 = {
  themeError: (msg: string) => `Theme-Fehler: ${msg} – Standard-Theme aktiv.`,
  themeObjectHint: 'Hell/Dunkel-Paar: im Roh-Dateieditor bearbeiten.',
  lineEndingsOnly: 'Nur Zeilenenden geändert (CRLF/LF oder Zeilenumbruch am Dateiende).',
  discardChanges: 'Ungespeicherte Änderungen verwerfen?',
  readonlyHint: 'Wird im Datei-Editor bearbeitet.',
  hiddenOnPhone: 'auf dem Handy ausgeblendet',
  search: 'Suchen',
  detail: (title: string) => `Details: ${title}`,
  open: 'Öffnen',
  range: 'Zeitraum',
  ranges: { '1h': '1 Std.', '6h': '6 Std.', '24h': '24 Std.', '7d': '7 Tage', '30d': '30 Tage' },
  latency: 'Antwortzeit',
  updated: 'Aktualisiert',
}
