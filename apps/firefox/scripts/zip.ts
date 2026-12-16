// The add-on and its private AMO review sources are separate uploads.
// Include only the tracked build inputs, never server code or local files.
import { cpSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = fileURLToPath(new URL('../', import.meta.url))
const root = join(here, '../..')
const stage = mkdtempSync(join(tmpdir(), 'lazyhundred-review-'))

function run(cwd: string, cmd: string[]) {
  const result = Bun.spawnSync(cmd, { cwd, stderr: 'inherit' })
  if (result.exitCode !== 0) throw new Error(`${cmd[0]} failed`)
  return result.stdout.toString()
}

function archive(dir: string, name: string) {
  const zip = join(here, name)
  rmSync(zip, { force: true })
  run(dir, ['zip', '-qr', zip, '.'])
  console.log(`Wrote ${zip}`)
}

try {
  const files = run(root, [
    'git', 'ls-files', '-z', '--', 'LICENSE', 'bun.lock',
    'apps/firefox/manifest.config.ts', 'apps/firefox/vite.config.ts', 'apps/firefox/package.json', 'apps/firefox/tsconfig.json',
    'apps/backend/apply/profile-fields.json', // form label vocabulary imported by shared
    'packages/extension', 'packages/cv', 'packages/shared/src', 'packages/shared/package.json',
    'packages/shared/tsconfig.json', 'packages/shared/theme.css', 'packages/shared/mascot/wink.webp', 'packages/shared/mascot/still.webp',
  ])
  for (const file of files.split('\0').filter(Boolean)) {
    const dest = join(stage, file)
    mkdirSync(dirname(dest), { recursive: true })
    cpSync(join(root, file), dest)
  }
  writeFileSync(join(stage, 'package.json'), JSON.stringify({
    name: 'lazyhundred', private: true, type: 'module', workspaces: ['apps/firefox', 'packages/*'],
  }, null, 2))
  // Drop unrelated workspace dependencies from the review lockfile.
  run(stage, ['bun', 'install', '--lockfile-only', '--ignore-scripts'])
  cpSync(join(here, 'scripts/review.md'), join(stage, 'README.md'))
  archive(stage, 'lazyhundred-firefox-source.zip')
  archive(join(here, 'dist-prod'), 'lazyhundred-firefox.zip')
} finally {
  rmSync(stage, { recursive: true, force: true })
}
