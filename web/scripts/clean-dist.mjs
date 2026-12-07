// Empties dist/ but keeps .placeholder (committed so go:embed always compiles).
import { mkdirSync, readdirSync, rmSync } from 'node:fs'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

const dist = join(dirname(fileURLToPath(import.meta.url)), '..', 'dist')
mkdirSync(dist, { recursive: true })
for (const name of readdirSync(dist)) {
  if (name === '.placeholder') continue
  rmSync(join(dist, name), { recursive: true, force: true })
}
