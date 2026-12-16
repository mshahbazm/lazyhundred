// The Chrome Web Store upload: dist-prod zipped, WITHOUT the manifest's `key`
// (the store refuses uploads that carry one and assigns the ID itself).
// dist-prod itself keeps the key, so the unpacked production build has the
// fixed ID the API trusts.

import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = fileURLToPath(new URL('..', import.meta.url))
const version = JSON.parse(readFileSync(join(here, 'package.json'), 'utf8')).version as string
const out = join(here, `lazyhundred-v${version}.zip`)

const stage = mkdtempSync(join(tmpdir(), 'lazyhundred-zip-'))
try {
  cpSync(join(here, 'dist-prod'), stage, { recursive: true })
  const manifestPath = join(stage, 'manifest.json')
  const manifest = JSON.parse(readFileSync(manifestPath, 'utf8')) as Record<string, unknown>
  if (manifest.version !== version || !manifest.key || manifest.short_name !== 'LazyHundred') {
    throw new Error('Expected a production build matching the version in apps/chrome/package.json')
  }
  delete manifest.key
  writeFileSync(manifestPath, JSON.stringify(manifest, null, 2))
  rmSync(out, { force: true })
  const zip = Bun.spawnSync(['zip', '-qr', out, '.'], { cwd: stage, stdout: 'inherit', stderr: 'inherit' })
  if (zip.exitCode !== 0) throw new Error(`zip failed (${zip.exitCode})`)
  console.log(`Wrote ${out} (manifest key stripped)`)
} finally {
  rmSync(stage, { recursive: true, force: true })
}
