import { expect, test } from 'vitest'
import {
  filterCatalog,
  groupByCategory,
  paramFormFields,
  tileFromTemplate,
  validateParams,
  type TemplateInfo,
} from './catalog'

function tpl(name: string, extra: Partial<TemplateInfo> = {}): TemplateInfo {
  return { name, origin: 'builtin', params: [], ...extra }
}

test('groupByCategory orders by Categories, unknown and missing last', () => {
  const g = groupByCategory([
    tpl('a', { category: 'monitoring' }),
    tpl('b', { category: 'network' }),
    tpl('c', { category: 'zzz' }),
    tpl('d'),
    tpl('e', { category: 'infrastructure' }),
  ])
  expect(g.map((x) => x.category)).toEqual(['infrastructure', 'network', 'monitoring', 'other'])
  expect(g[3].items.map((i) => i.key)).toEqual(['c', 'd'])
})

test('a family becomes one card with variants in backend order', () => {
  const g = groupByCategory([
    tpl('netdata-host', { category: 'monitoring', family: 'host', backend: 'netdata' }),
    tpl('host-prometheus', { category: 'monitoring', family: 'host', backend: 'prometheus' }),
    tpl('grafana', { category: 'monitoring' }),
    tpl('zabbix-host', { category: 'monitoring', family: 'host', backend: 'zabbix' }),
  ])
  expect(g).toHaveLength(1)
  const items = g[0].items
  expect(items.map((i) => i.title)).toEqual(['host', 'grafana'])
  expect(items[0].variants.map((v) => v.name)).toEqual(['host-prometheus', 'zabbix-host', 'netdata-host'])
  expect(items[1].variants).toHaveLength(1)
})

test('paramFormFields: secret params get the reference pattern and a hint', () => {
  const t = tpl('x', {
    params: [
      { name: 'url', required: true, secret: false, description: 'Base URL', default: 'http://h' },
      { name: 'key', required: true, secret: true },
    ],
  })
  const [url, key] = paramFormFields(t)
  expect(url).toMatchObject({ name: 'url', description: 'Base URL', default: 'http://h', secret: false })
  expect(url.pattern).toBeUndefined()
  expect(key.pattern).toBeDefined()
  expect(key.hint).toBeTruthy()
  const re = new RegExp(key.pattern!)
  expect(re.test('${EZDASH_SECRET_API_KEY}')).toBe(true)
  expect(re.test('${file:/run/secrets/key}')).toBe(true)
  expect(re.test('hunter2')).toBe(false)
  expect(re.test('${file:relative}')).toBe(false)
  expect(re.test('${EZDASH_SECRET_x}')).toBe(false)
})

test('validateParams: required and secret reference', () => {
  const fields = paramFormFields(
    tpl('x', {
      params: [
        { name: 'url', required: true, secret: false },
        { name: 'opt', required: false, secret: false },
        { name: 'key', required: false, secret: true },
      ],
    }),
  )
  expect(validateParams(fields, { url: '', key: 'plain' })).toEqual({ url: 'required', key: 'secret' })
  expect(validateParams(fields, { url: 'http://h', key: '${EZDASH_SECRET_K}' })).toEqual({})
})

test('tileFromTemplate keeps only entered params', () => {
  const t = tpl('x', { params: [{ name: 'url', required: true, secret: false }, { name: 'o', required: false, secret: false }] })
  expect(tileFromTemplate(t, { url: ' http://h ', o: '' })).toEqual({ template: 'x', params: { url: 'http://h' } })
  expect(tileFromTemplate(tpl('y'), {})).toEqual({ template: 'y' })
})

test('filterCatalog: name, description, category, case-insensitive; family via backend name', () => {
  const list = [
    tpl('grafana', { description: 'Dashboards and alerts', category: 'monitoring' }),
    tpl('zabbix-host', { family: 'host', backend: 'zabbix', category: 'monitoring' }),
    tpl('plex', { category: 'media' }),
  ]
  expect(filterCatalog(list, 'ALERTS').map((t) => t.name)).toEqual(['grafana'])
  expect(filterCatalog(list, 'media').map((t) => t.name)).toEqual(['plex'])
  expect(filterCatalog(list, 'zabbix').map((t) => t.name)).toEqual(['zabbix-host'])
  expect(filterCatalog(list, '  ')).toBe(list)
})
