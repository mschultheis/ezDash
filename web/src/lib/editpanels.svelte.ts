// State of the edit-mode side panels (sources, raw files, history, ...) and of
// the conflict dialog, kept out of App.svelte. At most one panel is open.
import type { ConflictError, EditFile } from './editor'
import { S5 } from './strings_m5'

export type Panel = 'sources' | 'files' | 'history' | 'kiosk' | 'catalog' | 'discovery'

export const panels = $state<{
  open: Panel | null
  /** file the files/history panel starts with */
  file: EditFile
  /** 409 of a write, with the content it was based on (if the caller had it) */
  conflict: { err: ConflictError; base: string | null } | null
  /** the raw file editor holds unsaved changes (set by FileEditor) */
  fileDirty: boolean
}>({ open: null, file: 'dashboard.yaml', conflict: null, fileDirty: false })

export function openPanel(p: Panel, file?: EditFile) {
  panels.open = p
  if (file) panels.file = file
}

export function closePanel() {
  panels.open = null
}

export function showConflict(err: ConflictError, base?: string | null) {
  panels.conflict = { err, base: base ?? null }
}

export function closeConflict() {
  panels.conflict = null
}

/** "Fertig": false if the user keeps editing instead of discarding unsaved file changes. */
export function confirmDone(confirmFn: (msg: string) => boolean = (m) => window.confirm(m)): boolean {
  return !panels.fileDirty || confirmFn(S5.discardChanges)
}

/** Leaving edit mode / signing out: close everything. */
export function resetPanels() {
  panels.open = null
  panels.conflict = null
  panels.fileDirty = false
}
