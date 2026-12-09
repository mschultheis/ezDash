// User-visible UI text of the core dashboard. The text itself lives in
// web/messages/<locale>.json (see lib/i18n.ts); these getters keep the call
// sites short and type-checked. The locale is fixed for the page's lifetime:
// changing it reloads the page.
import { m } from './i18n'
import type { Status } from './types'

export const S = {
  get allOk() { return m.s_all_ok() },
  warnings: (n: number) => m.s_warnings({ count: n }),
  errors: (n: number) => m.s_errors({ count: n }),
  get live() { return m.s_live() },
  get reconnecting() { return m.s_reconnecting() },
  get connecting() { return m.s_connecting() },
  get noAuth() { return m.s_no_auth() },
  get configError() { return m.s_config_error() },
  get configErrorNoConfig() { return m.s_config_error_no_config() },
  get loadError() { return m.s_load_error() },
  get loading() { return m.s_loading() },
  get noData() { return m.s_no_data() },
  get pages() { return m.s_pages() },
  status: {
    get ok() { return m.s_status_ok() },
    get warn() { return m.s_status_warn() },
    get error() { return m.s_status_error() },
    get unknown() { return m.s_status_unknown() },
  } satisfies Record<Status, string>,
  get reachable() { return m.s_reachable() },
  get unreachable() { return m.s_unreachable() },
  unknownWidget: (w: string) => m.s_unknown_widget({ w }),
  moreRows: (n: number) => m.s_more_rows({ n }),
  openLink: (title: string) => m.s_open_link({ title }),
}

/** "3 s ago" / "vor 3 s", up to days, for an age in milliseconds. */
export function ago(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000))
  if (s < 60) return m.s_ago_s({ n: s })
  const min = Math.floor(s / 60)
  if (min < 60) return m.s_ago_min({ n: min })
  const h = Math.floor(min / 60)
  if (h < 48) return m.s_ago_h({ n: h })
  return m.s_ago_d({ n: Math.floor(h / 24) })
}
