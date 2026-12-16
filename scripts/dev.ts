// `bun run dev:local`: everything local development needs, in one terminal.
//   1. Postgres is up (starts the Homebrew service if it isn't)
//   2. the backend built once (apps/backend/app), migrations applied, the company list
//      seeded (both idempotent)
//   3. the backend (http://localhost:8000: `npm run dev` in apps/backend = the Go server with
//      hot reload, the queue worker and Vite), the crawler, and the extension's Vite dev build
// The crawler runs the built binary, not `go run`: `go run` doesn't pass a signal on to the
// program it started, so stopping it here (when another process exits) left the crawler running.
// Each line is prefixed with its process name. Ctrl-C stops all of them.

import { $, spawn, type Subprocess } from 'bun'

const root = new URL('..', import.meta.url).pathname
const backend = root + 'apps/backend'
const PG = { host: '127.0.0.1', port: '5432' }

const COLORS = { backend: 36, crawler: 33, extension: 35, dev: 32 } as const
type Name = keyof typeof COLORS
const tag = (name: Name) => `\x1b[${COLORS[name]}m${name.padEnd(9)}\x1b[0m│ `
const say = (msg: string) => console.log(tag('dev') + msg)

async function postgresReady(): Promise<boolean> {
  return (await $`pg_isready -q -h ${PG.host} -p ${PG.port}`.nothrow().quiet()).exitCode === 0
}

async function ensurePostgres() {
  if (await postgresReady()) return
  say('Postgres is not running: starting it (brew services start postgresql@18)…')
  await $`brew services start postgresql@18`.quiet()
  for (let i = 0; i < 30 && !(await postgresReady()); i++) await Bun.sleep(500)
  if (!(await postgresReady())) {
    say('Postgres did not start. See “Prepare PostgreSQL” in README.md for one-time setup.')
    process.exit(1)
  }
}

async function step(label: string, cmd: string[], cwd = root) {
  say(label)
  const p = spawn(cmd, { cwd, stdout: 'inherit', stderr: 'inherit' })
  if ((await p.exited) !== 0) {
    say(`"${label}" failed; fix that first.`)
    process.exit(1)
  }
}

async function pipe(name: Name, stream: ReadableStream<Uint8Array>) {
  const decoder = new TextDecoder()
  let buffered = ''
  for await (const chunk of stream) {
    buffered += decoder.decode(chunk, { stream: true })
    const lines = buffered.split('\n')
    buffered = lines.pop() ?? ''
    for (const line of lines) console.log(tag(name) + line)
  }
  if (buffered) console.log(tag(name) + buffered)
}

const children = new Map<Name, Subprocess<'ignore', 'pipe', 'pipe'>>()
let stopping = false

function run(name: Name, cmd: string[], cwd = root) {
  const p = spawn(cmd, { cwd, stdin: 'ignore', stdout: 'pipe', stderr: 'pipe', env: { ...process.env, FORCE_COLOR: '1' } })
  children.set(name, p)
  void pipe(name, p.stdout)
  void pipe(name, p.stderr)
  void p.exited.then((code) => {
    children.delete(name)
    if (stopping) return
    say(`${name} exited (code ${code}); stopping the rest.`)
    void stop(code || 1)
  })
}

async function stop(code = 0) {
  if (stopping) return
  stopping = true
  for (const p of children.values()) p.kill('SIGINT') // the crawler finishes checks in flight
  await Promise.race([Promise.all([...children.values()].map((p) => p.exited)), Bun.sleep(35_000)])
  for (const p of children.values()) p.kill('SIGKILL')
  process.exit(code)
}

process.on('SIGINT', () => void stop(0))
process.on('SIGTERM', () => void stop(0))

await ensurePostgres()
await step('building the backend…', ['go', 'build', '-o', 'app', '.'], backend)
await step('applying migrations…', ['./app', 'migrate'], backend)
await step('seeding companies…', ['./app', 'crawl:seed'], backend)

say('starting the backend (http://localhost:8000/app/), the crawler and the extension build — Ctrl-C stops all')
run('backend', ['npm', 'run', 'dev'], backend)
run('crawler', ['./app', 'crawler'], backend)
run('extension', ['bun', 'run', 'dev'])
