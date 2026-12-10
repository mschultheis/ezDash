// Integration catalog of the editor: grouping, search and the param form of
// the templates served by GET /api/editor/integrations.
import { apiSend } from './auth'
import { m } from './i18n'
import { ApiError } from './auth'
import type { TileObj } from './editor'

export interface ParamInfo {
  name: string
  description?: string
  default?: string
  required: boolean
  secret: boolean
}

export interface TemplateInfo {
  name: string
  /** display name (meta.name) */
  title?: string
  /** integration hints by error class (meta.hints) */
  hints?: Record<string, string>
  description?: string
  category?: string
  icon?: string
  docs?: string
  service_version?: string
  verified?: 'live' | 'source' | 'docs'
  family?: string
  backend?: string
  /** builtin, user or user-shadows-builtin */
  origin: string
  params: ParamInfo[]
}

/** One card: a single template, or all backends of a family as variants. */
export interface CatalogCard {
  key: string
  title: string
  variants: TemplateInfo[]
}

export interface Integrations {
  integrations: TemplateInfo[]
  errors: string[]
}

/** Category order of the catalog; mirrors config.Categories in the server. */
export const CATEGORIES = [
  'infrastructure', 'network', 'security', 'storage', 'media',
  'downloads', 'home', 'monitoring', 'productivity', 'other',
]

/** Backend order of the variants of a family. */
export const BACKENDS = ['prometheus', 'zabbix', 'netdata', 'influx', 'glances']

/** Secret params only accept a reference (see docs/widget-templates.md). */
export const SECRET_PATTERN = '^\\$\\{(EZDASH_SECRET_[A-Z0-9_]+|file:/.+)\\}$'
/** Example references for the hint texts. */
export const REF_EXAMPLES = { env: '${EZDASH_SECRET_NAME}', file: '${file:/path}' }
const secretRe = new RegExp(SECRET_PATTERN)

export const getIntegrations = () => apiSend<Integrations>('GET', '/api/editor/integrations')

function backendRank(b: string | undefined): number {
  const i = BACKENDS.indexOf(b ?? '')
  return i < 0 ? BACKENDS.length : i
}

const BACKEND_WORDS = 'prometheus|zabbix|netdata|influx(?:db)?|glances'
const suffixRe = new RegExp(`\\s*(?:\\(\\s*(?:${BACKEND_WORDS})\\s*\\)|[-–—:]\\s*(?:${BACKEND_WORDS}))\\s*$`, 'i')

/** Display title of a family card: the variant's title without its backend suffix. */
export function familyTitle(v: TemplateInfo): string {
  const raw = v.title ?? ''
  const t = new RegExp(`^(?:${BACKEND_WORDS})$`, 'i').test(raw.trim()) ? '' : raw.replace(suffixRe, '').trim()
  return t || v.family || v.name
}

/**
 * Groups templates by category (order of CATEGORIES, unknown or missing last)
 * and, inside a category, templates sharing a family into one card. Cards
 * keep the order of the list; a family card sits where its first variant is.
 */
export function groupByCategory(list: TemplateInfo[]): { category: string; items: CatalogCard[] }[] {
  const cats = new Map<string, CatalogCard[]>()
  const families = new Map<string, CatalogCard>()
  for (const t of list) {
    const cat = t.category && CATEGORIES.includes(t.category) ? t.category : 'other'
    let items = cats.get(cat)
    if (!items) cats.set(cat, (items = []))
    if (t.family) {
      const fk = `${cat}/${t.family}`
      const card = families.get(fk)
      if (card) {
        card.variants.push(t)
        continue
      }
      const c = { key: `family:${fk}`, title: '', variants: [t] }
      families.set(fk, c)
      items.push(c)
    } else {
      items.push({ key: t.name, title: t.title || t.name, variants: [t] })
    }
  }
  for (const c of families.values()) {
    c.variants.sort((a, b) => backendRank(a.backend) - backendRank(b.backend))
    c.title = familyTitle(c.variants[0])
  }
  return CATEGORIES.filter((c) => cats.has(c)).map((category) => ({ category, items: cats.get(category)! }))
}

/**
 * Case-insensitive search in name, title, family, backend, description and
 * category. A match keeps every variant of its family (the card stays whole).
 */
export function filterCatalog(list: TemplateInfo[], q: string): TemplateInfo[] {
  const needle = q.trim().toLowerCase()
  if (!needle) return list
  const hit = (t: TemplateInfo) =>
    [t.name, t.title, t.family, t.backend, t.description, t.category].some((s) => s?.toLowerCase().includes(needle))
  const families = new Set(list.filter((t) => t.family && hit(t)).map((t) => `${t.category ?? ''}/${t.family}`))
  return list.filter((t) => hit(t) || (t.family && families.has(`${t.category ?? ''}/${t.family}`)))
}

export interface ParamField {
  name: string
  description: string
  default: string
  required: boolean
  secret: boolean
  /** HTML pattern of the input (secret params only) */
  pattern?: string
  /** how to supply the value (secret params only) */
  hint?: string
}

/** The form of a template: one field per param. */
export function paramFormFields(t: TemplateInfo): ParamField[] {
  return t.params.map((p) => ({
    name: p.name,
    description: p.description ?? '',
    default: p.default ?? '',
    required: p.required,
    secret: p.secret,
    ...(p.secret ? { pattern: SECRET_PATTERN, hint: m.catalog_secret_hint(REF_EXAMPLES) } : {}),
  }))
}

/** Param name -> message key of the error, for fields that cannot be used. */
export function validateParams(fields: ParamField[], values: Record<string, string>): Record<string, 'required' | 'secret'> {
  const errs: Record<string, 'required' | 'secret'> = {}
  for (const f of fields) {
    const v = (values[f.name] ?? '').trim()
    if (!v && f.required && !f.default) errs[f.name] = 'required'
    else if (v && f.secret && !secretRe.test(v)) errs[f.name] = 'secret'
  }
  return errs
}

/** The dashboard tile of a template and the entered values (blank = template default). */
export function tileFromTemplate(t: TemplateInfo, values: Record<string, string>): TileObj {
  const params: Record<string, string> = {}
  for (const p of t.params) {
    const v = (values[p.name] ?? '').trim()
    if (v) params[p.name] = v
  }
  const tile: TileObj = { template: t.name }
  if (Object.keys(params).length) tile.params = params
  return tile
}

/** Text of a failed test call; a 429 names the wait if the server sent Retry-After. */
export function testErrorText(e: unknown, fallback: string): string {
  if (e instanceof ApiError && e.status === 429 && e.retryAfter) return m.catalog_test_rate_limited({ seconds: e.retryAfter })
  return e instanceof Error && e.message ? e.message : fallback
}
