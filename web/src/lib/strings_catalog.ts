// UI text of the integration catalog and the test report; the text lives in
// web/messages/<locale>.json.
import { m } from './i18n'
import { REF_EXAMPLES } from './catalog'

type Msgs = Record<string, (() => string) | undefined>
const lookup = (key: string): string => (m as unknown as Msgs)[key]?.() ?? ''

export const SC = {
  get title() { return m.catalog_title() },
  get button() { return m.catalog_button() },
  get search() { return m.catalog_search() },
  get none() { return m.catalog_none() },
  get loading() { return m.catalog_loading() },
  get loadFailed() { return m.catalog_load_failed() },
  get templateErrors() { return m.catalog_template_errors() },
  get docs() { return m.catalog_docs() },
  get monitoringSystem() { return m.catalog_monitoring_system() },
  get required() { return m.catalog_required() },
  get secretInvalid() { return m.catalog_secret_invalid(REF_EXAMPLES) },
  get back() { return m.catalog_back() },
  get test() { return m.catalog_test() },
  get testing() { return m.catalog_testing() },
  get add() { return m.catalog_add() },
  get adding() { return m.catalog_adding() },
  get added() { return m.catalog_added() },
  get page() { return m.catalog_page() },
  get group() { return m.catalog_group() },
  get noParams() { return m.catalog_no_params() },
  get noGroup() { return m.catalog_no_group() },
  get fixErrors() { return m.catalog_fix_errors() },
  get testFailed() { return m.catalog_test_failed() },
  get discovered() { return m.catalog_test_discovered() },
  tested: (version: string) => m.catalog_tested_with({ version }),
  defaultValue: (value: string) => m.catalog_default({ value }),
  category: (c: string) => lookup(`catalog_category_${c}`) || c,
  backend: (b: string) => lookup(`catalog_backend_${b}`) || b,
  origin: (o: string) => lookup(`catalog_origin_${o.replace(/-/g, '_')}`) || o,
  verified: (v: string) => lookup(`catalog_verified_${v}`) || v,
  report: {
    get title() { return m.test_title() },
    get ok() { return m.test_ok() },
    get failed() { return m.test_failed() },
    get none() { return m.test_no_steps() },
    get contentType() { return m.test_content_type() },
    get body() { return m.test_body() },
    get button() { return m.test_button() },
    step: (kind: string) => lookup(`test_step_${kind}`) || kind,
  },
}
