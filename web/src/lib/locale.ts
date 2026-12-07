/** UI locale for numbers and dates: the document language (index.html: de), not the browser's. */
export function uiLocale(): string {
  return (typeof document !== 'undefined' && document.documentElement.lang) || 'de'
}
