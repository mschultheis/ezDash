// Form model built from the editor JSON schemas (GET /api/editor/schema).
import { S4 } from './strings_m4'
import { fieldLabel } from './i18n'

/** The subset of JSON Schema (plus x-ezdash-* annotations) the form reads. */
export interface JSONSchema {
  type?: string | string[]
  enum?: unknown[]
  pattern?: string
  properties?: Record<string, JSONSchema | boolean>
  additionalProperties?: JSONSchema | boolean
  items?: JSONSchema
  required?: string[]
  maxItems?: number
  oneOf?: unknown[]
  'x-ezdash-label'?: string
  'x-ezdash-widgets'?: string[]
  'x-ezdash-secret'?: boolean
  'x-ezdash-secret-keys'?: string
  'x-ezdash-readonly'?: boolean
  [k: string]: unknown
}

export type FieldKind = 'text' | 'number' | 'bool' | 'select' | 'list' | 'map' | 'object' | 'readonly'

export interface Field {
  key: string
  label: string
  kind: FieldKind
  required: boolean
  /** only secret references allowed (x-ezdash-secret) */
  secret: boolean
  options?: string[]
  pattern?: RegExp
  integer?: boolean
  maxItems?: number
  /** object: sub fields */
  fields?: Field[]
  /** list: the item */
  item?: Field
  /** map: keys whose values are secrets (x-ezdash-secret-keys) */
  secretKeys?: RegExp
  /** oneOf with a string variant and no type (e.g. theme): text, or readonly when the value is an object */
  stringOrOther?: boolean
}

/** Fields that a template tile may override (all others come from the template). */
const TEMPLATE_FIELDS = ['template', 'params', 'id', 'title', 'icon', 'href', 'size', 'interval', 'range', 'check']

/** Go regexps may start with an inline (?i); JS needs the i flag instead. */
export function goRegExp(src: string): RegExp | undefined {
  let flags = ''
  if (src.startsWith('(?i)')) {
    src = src.slice(4)
    flags = 'i'
  }
  try {
    return new RegExp(src, flags)
  } catch {
    return undefined
  }
}

function typeOf(s: JSONSchema): string | undefined {
  if (Array.isArray(s.type)) return s.type.includes('string') ? 'string' : s.type[0]
  return s.type
}

function toField(key: string, s: JSONSchema, required: boolean): Field {
  const f: Field = {
    key,
    label: s['x-ezdash-label'] ? fieldLabel(s['x-ezdash-label']) : key,
    kind: 'text',
    required,
    secret: s['x-ezdash-secret'] === true,
  }
  const t = typeOf(s)
  if (Array.isArray(s.enum)) {
    f.kind = 'select'
    f.options = s.enum.map(String)
  } else if (t === 'number' || t === 'integer') {
    f.kind = 'number'
    f.integer = t === 'integer'
  } else if (t === 'boolean') {
    f.kind = 'bool'
  } else if (t === 'array') {
    f.kind = 'list'
    f.item = toField('', s.items ?? { type: 'string' }, false)
    if (typeof s.maxItems === 'number') f.maxItems = s.maxItems
  } else if (t === 'object') {
    if (s.properties) {
      f.kind = 'object'
      f.fields = objectFields(s, () => true)
    } else {
      f.kind = 'map'
      const k = s['x-ezdash-secret-keys']
      if (typeof k === 'string') f.secretKeys = goRegExp(k)
    }
  }
  else if (!t && Array.isArray(s.oneOf) && s.oneOf.some((o) => !!o && typeof o === 'object' && (o as JSONSchema).type === 'string'))
    f.stringOrOther = true
  if (typeof s.pattern === 'string') f.pattern = goRegExp(s.pattern)
  return f
}

// Form order of known keys (schema JSON from Go has sorted keys); unknown
// keys follow in schema order.
const ORDER = [
  // tiles
  'title', 'icon', 'widget', 'size', 'href', 'template', 'params', 'interval', 'range', 'values', 'series', 'sparkline', 'check',
  // value / series bindings
  'label', 'source', 'query', 'unit', 'decimals', 'warn', 'crit', 'max', 'below',
  // sources
  'type', 'url', 'method', 'command', 'args', 'token', 'headers', 'body', 'env', 'timeout', 'insecure_tls',
  'id',
]
const rank = (k: string) => {
  const i = ORDER.indexOf(k)
  return i < 0 ? ORDER.length : i
}

function objectFields(s: JSONSchema, show: (key: string, p: JSONSchema) => boolean, extraRequired: string[] = []): Field[] {
  const req = new Set([...(s.required ?? []), ...extraRequired])
  const out: Field[] = []
  const props = Object.entries(s.properties ?? {}).sort(([a], [b]) => rank(a) - rank(b))
  for (const [key, p] of props) {
    if (typeof p !== 'object' || !show(key, p)) continue
    out.push(toField(key, p, req.has(key)))
  }
  return out
}

/**
 * The form fields of schema for value. Fields with x-ezdash-widgets show only
 * for those widgets (widget defaults to value.widget). A tile schema (it has a
 * "template" property): with a template set, only the template, its params and
 * the overridable fields show; without, params is hidden and widget required.
 * oneOf alternatives are ignored (the server validates them).
 */
export function fieldsFor(schema: JSONSchema, value: Record<string, unknown> | null | undefined, widget?: string): Field[] {
  const v = value ?? {}
  const w = widget ?? (typeof v.widget === 'string' ? v.widget : undefined)
  const isTileSchema = !!schema.properties && 'template' in schema.properties
  const isTemplate = isTileSchema && typeof v.template === 'string' && v.template !== ''
  const fields = objectFields(
    schema,
    (key, p) => {
      if (isTemplate) return TEMPLATE_FIELDS.includes(key)
      if (isTileSchema && key === 'params') return false
      const ws = p['x-ezdash-widgets']
      return !Array.isArray(ws) || !w || ws.includes(w)
    },
    isTileSchema ? [isTemplate ? 'template' : 'widget'] : [],
  )
  // A template tile is defined by its template: show it first.
  if (isTemplate) fields.sort((a, b) => Number(TEMPLATE_FIRST.has(b.key)) - Number(TEMPLATE_FIRST.has(a.key)))
  // string-or-object properties (theme): an object value is edited in the raw file editor.
  for (const f of fields) if (f.stringOrOther && v[f.key] && typeof v[f.key] === 'object') f.kind = 'readonly'
  return fields
}

const TEMPLATE_FIRST = new Set(['template', 'params'])

// Same rule as the server's refOnly, limited to the reference kinds the
// loader resolves: an optional word and a space ("Bearer "), then one or
// more ${EZDASH_SECRET_…} / ${file:…} references.
const SECRET_REF = /^(?:[A-Za-z]+ )?(?:\$\{(?:EZDASH_SECRET_[A-Za-z0-9_]+|file:[^{}]+)\})+$/

export function isSecretRef(s: string): boolean {
  return SECRET_REF.test(s)
}

/** Whether key of a map field holds a secret. */
export function isSecretKey(f: Field, key: string): boolean {
  return !!f.secretKeys && f.secretKeys.test(key)
}

const isEmpty = (v: unknown) => v === undefined || v === null || v === ''

/** Error message for value of field f (not recursing into objects/lists), or null. */
export function validateField(f: Field, value: unknown): string | null {
  if (isEmpty(value)) return f.required ? S4.fieldRequired : null
  switch (f.kind) {
    case 'number':
      if (typeof value !== 'number' || !Number.isFinite(value)) return S4.fieldNumber
      if (f.integer && !Number.isInteger(value)) return S4.fieldInteger
      return null
    case 'select':
      return f.options?.includes(String(value)) ? null : S4.fieldInvalid
    case 'list':
      if (f.required && Array.isArray(value) && value.length === 0) return S4.fieldRequired
      if (f.maxItems !== undefined && Array.isArray(value) && value.length > f.maxItems) return S4.fieldMaxItems(f.maxItems)
      return null
    case 'map':
      if (value && typeof value === 'object')
        for (const [k, v] of Object.entries(value))
          if (isSecretKey(f, k) && typeof v === 'string' && v !== '' && !isSecretRef(v)) return S4.secretOnly
      return null
    case 'text': {
      const s = String(value)
      if (f.secret && !isSecretRef(s)) return S4.secretOnly
      if (f.pattern && !f.pattern.test(s)) return S4.fieldInvalid
      return null
    }
    default:
      return null
  }
}

/**
 * All errors of value against fields, keyed by path (a.b, list[0].c).
 * An empty object means valid.
 */
export function validateAll(fields: Field[], value: Record<string, unknown> | null | undefined, prefix = ''): Record<string, string> {
  const out: Record<string, string> = {}
  const v = value ?? {}
  for (const f of fields) {
    const path = prefix + f.key
    const x = v[f.key]
    const e = validateField(f, x)
    if (e) out[path] = e
    if (f.kind === 'object' && f.fields && x && typeof x === 'object')
      Object.assign(out, validateAll(f.fields, x as Record<string, unknown>, path + '.'))
    if (f.kind === 'list' && f.item && Array.isArray(x))
      x.forEach((it, i) => {
        const ip = `${path}[${i}]`
        if (f.item!.kind === 'object' && f.item!.fields)
          Object.assign(out, validateAll(f.item!.fields, it as Record<string, unknown>, ip + '.'))
        else {
          const ie = validateField(f.item!, it)
          if (ie) out[ip] = ie
        }
      })
  }
  return out
}

/** value without empty strings, lists and objects (recursively); undefined/null dropped too. */
export function clean<T>(value: T): T {
  return cleanAny(value) as T
}

function cleanAny(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(cleanAny).filter((x) => x !== undefined)
  if (v && typeof v === 'object') {
    const out: Record<string, unknown> = {}
    for (const [k, x] of Object.entries(v)) {
      const c = cleanAny(x)
      if (c === undefined || c === null || c === '') continue
      if (Array.isArray(c) && c.length === 0) continue
      if (c && typeof c === 'object' && !Array.isArray(c) && Object.keys(c).length === 0) continue
      out[k] = c
    }
    return out
  }
  return v === null ? undefined : v
}
