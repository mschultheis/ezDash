import { expect, test } from 'vitest'
import { clean, fieldsFor, isSecretKey, isSecretRef, validateAll, validateField, type Field, type JSONSchema } from './schemaform'
import fixture from './testdata/editor-schema.json'

const tile = fixture.tile as JSONSchema
const sources = fixture.sources as Record<string, JSONSchema>
const keys = (fs: Field[]) => fs.map((f) => f.key)
const field = (fs: Field[], k: string) => fs.find((f) => f.key === k)!

test('fieldsFor shows widget-specific fields by x-ezdash-widgets', () => {
  const stat = keys(fieldsFor(tile, { widget: 'stat' }, 'stat'))
  expect(stat).toContain('values')
  expect(stat).not.toContain('series')
  const ts = keys(fieldsFor(tile, { widget: 'timeseries' }, 'timeseries'))
  expect(ts).toContain('series')
  expect(ts).not.toContain('values')
  expect(ts).not.toContain('sparkline')
})

test('fieldsFor takes the widget from the value when not given', () => {
  expect(keys(fieldsFor(tile, { widget: 'timeseries' }))).toContain('series')
})

test('fieldsFor: field kinds and labels', () => {
  const fs = fieldsFor(tile, { widget: 'stat' }, 'stat')
  expect(field(fs, 'title')).toMatchObject({ kind: 'text', label: 'Titel' })
  expect(field(fs, 'widget')).toMatchObject({ kind: 'select', required: true })
  expect(field(fs, 'widget').options).toContain('list')
  expect(field(fs, 'sparkline').kind).toBe('bool')
  expect(field(fs, 'check').kind).toBe('object')
  expect(keys(field(fs, 'check').fields!)).toEqual(['http', 'tcp'])
  const values = field(fs, 'values')
  expect(values.kind).toBe('list')
  expect(values.item?.kind).toBe('object')
  const item = values.item!.fields!
  expect(field(item, 'decimals')).toMatchObject({ kind: 'number', integer: true })
  expect(field(item, 'source').required).toBe(true)
  expect(field(item, 'label').required).toBe(false)
})

test('fieldsFor: label falls back to the key', () => {
  const fs = fieldsFor({ type: 'object', properties: { foo: { type: 'string' } } }, {})
  expect(field(fs, 'foo').label).toBe('foo')
})

test('fieldsFor: template tile shows template, params and overrides only', () => {
  const fs = fieldsFor(tile, { template: 'node', widget: 'stat' })
  const k = keys(fs)
  for (const want of ['template', 'params', 'id', 'title', 'icon', 'href', 'size', 'interval', 'range', 'check'])
    expect(k).toContain(want)
  for (const no of ['widget', 'values', 'series', 'sparkline']) expect(k).not.toContain(no)
  expect(field(fs, 'params').kind).toBe('map')
  expect(field(fs, 'template').required).toBe(true)
})

test('fieldsFor: widget tile hides params', () => {
  expect(keys(fieldsFor(tile, { widget: 'stat' }))).not.toContain('params')
})

test('fieldsFor: secret markers', () => {
  const zabbix = fieldsFor(sources.zabbix, { type: 'zabbix' })
  expect(field(zabbix, 'token').secret).toBe(true)
  expect(field(zabbix, 'url').secret).toBe(false)
  const headers = field(fieldsFor(sources.http, { type: 'http' }), 'headers')
  expect(headers.kind).toBe('map')
  expect(isSecretKey(headers, 'Authorization')).toBe(true)
  expect(isSecretKey(headers, 'X-API-KEY')).toBe(true)
  expect(isSecretKey(headers, 'Accept')).toBe(false)
})

test('isSecretRef', () => {
  expect(isSecretRef('${EZDASH_SECRET_A}')).toBe(true)
  expect(isSecretRef('Bearer ${EZDASH_SECRET_A}')).toBe(true)
  expect(isSecretRef('${file:/secrets/token}')).toBe(true)
  expect(isSecretRef('abc')).toBe(false)
  expect(isSecretRef('Bearer abc')).toBe(false)
  expect(isSecretRef('${HOME}')).toBe(false)
  expect(isSecretRef('')).toBe(false)
})

test('validateField: size pattern', () => {
  const size = field(fieldsFor(tile, { widget: 'stat' }), 'size')
  expect(validateField(size, '9x1')).not.toBeNull()
  expect(validateField(size, '4x2')).toBeNull()
  expect(validateField(size, '')).toBeNull()
  expect(validateField(size, undefined)).toBeNull()
})

test('validateField: required, enum, number, integer', () => {
  const fs = fieldsFor(tile, { widget: 'stat' })
  expect(validateField(field(fs, 'widget'), '')).toBe('Pflichtfeld.')
  expect(validateField(field(fs, 'widget'), 'bogus')).not.toBeNull()
  const item = field(fs, 'values').item!.fields!
  expect(validateField(field(item, 'decimals'), 1.5)).not.toBeNull()
  expect(validateField(field(item, 'decimals'), 2)).toBeNull()
  expect(validateField(field(item, 'warn'), Number.NaN)).not.toBeNull()
})

test('validateField: secret rule', () => {
  const token = field(fieldsFor(sources.zabbix, {}), 'token')
  const msg = 'Nur Verweise wie ${EZDASH_SECRET_NAME} oder ${file:/secrets/…} erlaubt.'
  expect(validateField(token, 'plain')).toBe(msg)
  expect(validateField(token, '${EZDASH_SECRET_ZBX}')).toBeNull()
  const headers = field(fieldsFor(sources.http, {}), 'headers')
  expect(validateField(headers, { Authorization: 'Bearer abc' })).toBe(msg)
  expect(validateField(headers, { Authorization: 'Bearer ${EZDASH_SECRET_X}', Accept: 'x' })).toBeNull()
})

test('validateAll walks nested fields and lists', () => {
  const v = { widget: 'stat', size: '9x9', values: [{ source: 'a' }] }
  const errs = validateAll(fieldsFor(tile, v), v)
  expect(Object.keys(errs).sort()).toEqual(['size', 'values[0].query'])
  const ok = { widget: 'stat', values: [{ source: 'a', query: 'q' }] }
  expect(validateAll(fieldsFor(tile, ok), ok)).toEqual({})
})

test('clean removes empty strings, lists and objects', () => {
  expect(clean({ title: '', values: [] })).toEqual({})
  expect(clean({ title: 'x', check: { http: '' }, values: [{ source: 'a', unit: '' }], sparkline: false })).toEqual({
    title: 'x',
    values: [{ source: 'a' }],
    sparkline: false,
  })
  expect(clean({ n: 0, u: undefined, z: null })).toEqual({ n: 0 })
})

test('fieldsFor orders fields sensibly (schema JSON keys are sorted)', () => {
  expect(keys(fieldsFor(tile, { widget: 'stat' }))).toEqual([
    'title', 'icon', 'widget', 'size', 'href', 'template', 'interval', 'range', 'values', 'sparkline', 'check', 'id',
  ])
  expect(keys(fieldsFor(tile, { template: 'node' })).slice(0, 3)).toEqual(['template', 'params', 'title'])
  expect(keys(fieldsFor(sources.http, {})).slice(0, 3)).toEqual(['type', 'url', 'method'])
  const item = field(fieldsFor(tile, { widget: 'stat' }), 'values').item!.fields!
  expect(keys(item).slice(0, 4)).toEqual(['label', 'source', 'query', 'unit'])
})

const themeSchema: JSONSchema = {
  properties: {
    title: { type: 'string' },
    theme: { oneOf: [{ type: 'string' }, { type: 'object', properties: { dark: { type: 'string' }, light: { type: 'string' } } }] },
  },
}

test('oneOf with a string variant: text field for a string or absent value', () => {
  expect(field(fieldsFor(themeSchema, { theme: 'daylight' }), 'theme').kind).toBe('text')
  expect(field(fieldsFor(themeSchema, {}), 'theme').kind).toBe('text')
})

test('oneOf with a string variant: read-only when the value is an object', () => {
  const f = field(fieldsFor(themeSchema, { theme: { dark: 'graphite', light: 'daylight' } }), 'theme')
  expect(f.kind).toBe('readonly')
  expect(validateField(f, { dark: 'a' })).toBeNull()
})
