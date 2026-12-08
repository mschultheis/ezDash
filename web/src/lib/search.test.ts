import { expect, test } from 'vitest'
import { isSlashShortcut, resultPage, searchAction, searchTiles, webQuery, webSearchURL } from './search'
import type { Dashboard, TileDef } from './types'

function tile(id: string, title: string, p: Partial<TileDef> = {}): TileDef {
  return {
    id, title, icon: '', href: '', widget: 'stat', w: 2, h: 2, sparkline: false, range: 0,
    series: [], values: [], mobile: null, keywords: [], ...p,
  }
}

const d = {
  pages: [
    {
      name: 'Übersicht',
      groups: [
        { name: 'Speicher', showTitle: true, tiles: [tile('a', 'Backup'), tile('b', 'Synology NAS')] },
        { name: 'Netz', showTitle: true, tiles: [tile('c', 'Router', { keywords: ['nas', 'cpu'] }), tile('d', 'NAS Disk', { mobile: { w: 2, h: 2, hide: true } })] },
      ],
    },
    { name: 'Server', groups: [{ name: 'Last', showTitle: false, tiles: [tile('e', 'CPU')] }] },
  ],
} as unknown as Dashboard

test('finds by title and keyword, title prefix first', () => {
  expect(searchTiles(d, 'nas').map((h) => h.tile.id)).toEqual(['d', 'b', 'c'])
})
test('all words must match', () => {
  expect(searchTiles(d, 'netz cpu').map((h) => h.tile.id)).toEqual(['c'])
})
test('accents and case are ignored, page names match', () => {
  expect(searchTiles(d, 'ubersicht')).toHaveLength(4)
  expect(searchTiles(d, 'ÜBERSICHT')).toHaveLength(4)
})
test('empty query has no hits; hit carries page and group', () => {
  expect(searchTiles(d, '  ')).toEqual([])
  expect(searchTiles(d, 'cpu').find((h) => h.tile.id === 'e')).toMatchObject({ page: 'Server', group: 'Last' })
})
test('resultPage groups by source page', () => {
  const p = resultPage(searchTiles(d, 'nas'))
  expect(p.groups.map((g) => [g.name, g.showTitle, g.tiles.length])).toEqual([['Übersicht', true, 3]])
})
test('webSearchURL encodes and defaults', () => {
  expect(webSearchURL('https://duckduckgo.com/?q={q}', 'a b&c')).toBe('https://duckduckgo.com/?q=a%20b%26c')
  expect(webSearchURL('', 'x')).toBe('https://duckduckgo.com/?q=x')
})
test('searchAction', () => {
  expect(searchAction('?wetter', 3)).toBe('web')
  expect(searchAction('xyz', 0)).toBe('web')
  expect(searchAction('nas', 2)).toBe('first')
  expect(searchAction('', 0)).toBe('none')
  expect(searchAction('?', 0)).toBe('none')
  expect(webQuery(' ? wetter ')).toBe('wetter')
})
test('isSlashShortcut', () => {
  const ev = (o: object, target: Element) => ({ key: '/', ...o, target }) as unknown as KeyboardEvent
  expect(isSlashShortcut(ev({}, document.body))).toBe(true)
  expect(isSlashShortcut(ev({ shiftKey: true }, document.body))).toBe(true)
  expect(isSlashShortcut(ev({}, document.createElement('input')))).toBe(false)
  const ce = document.createElement('div')
  ce.setAttribute('contenteditable', 'true')
  expect(isSlashShortcut(ev({}, ce))).toBe(false)
  expect(isSlashShortcut(ev({ ctrlKey: true }, document.body))).toBe(false)
  expect(isSlashShortcut({ key: 'a', target: document.body } as unknown as KeyboardEvent)).toBe(false)
})
