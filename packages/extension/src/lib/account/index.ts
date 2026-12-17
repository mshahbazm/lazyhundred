// The person's account data (AccountData: profile, answers, pending questions,
// CVs, applications). The API is the truth. This browser session's copy lives
// in chrome.storage.session: memory only, never written to disk, gone when the
// browser closes or the person signs out. It is shared by every part of the
// extension with session access (panel and background), so they both
// read the same thing and hear the same changes.
//
//   get(key)          the current value (loaded from the API the first time)
//   update(key, fn)   change it: written to the API, then to the session copy
//   onChange(key, cb) follow it
//   awaitReading(id)  follow our backend reading an uploaded CV into the profile
//   awaitWriting(id)  follow our backend writing a tailored CV (lib/account/cvs draws it)
//
// Before sign-in (the first-run questions come first) a change is kept as a
// draft in the session copy and sent up by flushDraft() once signed in.

import type { SubmitSnapshot } from '../messaging'
import type { ApplyOutcomeInput, FitEvidence, FitEvidenceInput, Resume, ResumeDetail, ResumeStatus } from '@lazyhundred/shared'
import * as store from '../store'
import { type AccountData, type ResumeVariant, accountDefaults, normalizeProfile } from '../types'
import * as api from '../api'
import { ApiFailure } from '../api'
import { fromResume, records } from './records'

type Key = keyof AccountData

/** What the session copy holds besides the data itself. */
type Meta = { profileVersion?: number; draft?: boolean }
const META = '_account'
/** Batch apply's in-flight answers (submit snapshots, an outcome the API hasn't taken yet). */
const APPLY = '_apply'

const session = () => chrome.storage.session

async function readCached<K extends Key>(key: K): Promise<AccountData[K] | undefined> {
  return (await session().get(key))[key] as AccountData[K] | undefined
}

async function readMeta(): Promise<Meta> {
  return ((await session().get(META))[META] as Meta | undefined) ?? {}
}

const writeMeta = async (patch: Meta) => session().set({ [META]: { ...(await readMeta()), ...patch } })

const signedIn = async () => (await store.get('auth')) !== null

/** Loads one key from the API into the session copy and returns it. */
export async function load<K extends Key>(key: K): Promise<AccountData[K]> {
  const { value, version } = await records[key].load()
  await session().set({ [key]: value })
  if (key === 'profile') await writeMeta({ profileVersion: version })
  return value
}

/** Adds what the person said about a gap in a fit to their profile (the backend writes it), then reloads the profile copy. */
export async function addEvidence(input: FitEvidenceInput): Promise<FitEvidence> {
  const added = await api.addFitEvidence(input)
  await load('profile')
  return added
}

export async function get<K extends Key>(key: K): Promise<AccountData[K]> {
  const cached = await readCached(key)
  if (cached !== undefined) return key === 'profile' ? (normalizeProfile(cached) as AccountData[K]) : cached
  if (!(await signedIn())) return accountDefaults()[key]
  return load(key)
}

// One write at a time per key, so update()'s read always sees the last write.
const chains = new Map<Key, Promise<unknown>>()

function enqueue<R>(key: Key, task: () => Promise<R>): Promise<R> {
  const run = (chains.get(key) ?? Promise.resolve()).then(task, task)
  chains.set(key, run.catch(() => undefined))
  return run
}

/** A dashboard edit can change a rate or link between fills. Read the saved
 *  document on demand without replacing a panel editor's in-progress copy. */
export async function profileForFill(): Promise<AccountData['profile']> {
  const owner = await store.get('auth')
  if (!owner) return get('profile')
  const fresh = await records.profile.load().catch(() => undefined)
  if ((await store.get('auth'))?.userId !== owner.userId) return accountDefaults().profile
  return fresh?.value ?? get('profile')
}

/** The server excludes questions the current profile can already answer.
 *  Refresh this view after a profile edit without deleting any questions. */
export function refreshPending() {
  return enqueue('pendingQuestions', () => load('pendingQuestions'))
}

/**
 * Changes one key. Signed in: the change is written to the API and the session
 * copy takes the server's answer. If the API refuses, the copy is reloaded from
 * the server (the truth) and the error is passed on.
 */
export function update<K extends Key>(key: K, fn: (current: AccountData[K]) => AccountData[K]): Promise<AccountData[K]> {
  return enqueue(key, async () => {
    const before = await get(key)
    const after = fn(structuredClone(before))
    if (!(await signedIn())) {
      await session().set({ [key]: after })
      await writeMeta({ draft: true })
      return after
    }
    try {
      const { profileVersion } = await readMeta()
      const saved = await records[key].save(before, after, profileVersion)
      await session().set({ [key]: saved.value })
      if (key === 'profile') await writeMeta({ profileVersion: saved.version })
      return saved.value
    } catch (e) {
      await load(key).catch(() => undefined)
      throw e
    }
  })
}

/** Keys whose value is a list of records. */
type ListKey = { [K in Key]: AccountData[K] extends { id: string }[] ? K : never }[Key]
type RecordOf<K extends ListKey> = AccountData[K][number]

/**
 * Appends one record and returns it as the server saved it: with the server's
 * id, which replaces the temporary one. `others` may adjust the existing
 * records in the same write (e.g. only one default CV).
 */
export async function add<K extends ListKey>(
  key: K,
  build: (list: AccountData[K]) => RecordOf<K>,
  others: (list: AccountData[K]) => AccountData[K] = (list) => list,
): Promise<RecordOf<K>> {
  const saved = (await update(key, (list) => [...others(list), build(list)] as AccountData[K])) as RecordOf<K>[]
  // syncCollection keeps the order, so the new record is the last one.
  return saved[saved.length - 1]!
}

// ---------- CV reading ----------
// Our backend reads every uploaded CV into the profile; the extension reads
// none itself. A CV's status says how far it got: pending (the server has no
// AI yet: read later), learning (being read), done, failed.

const READ_POLL_MS = 3000
/** How long one watch lasts; the CV list looks again when it is next opened. */
const READ_WATCH_MS = 3 * 60_000

const waitingOnUs = (status: ResumeStatus | undefined) => status === 'pending' || status === 'learning'

/**
 * Takes the CVs' reading status (and the tags a reading gives them) from the
 * API into the session copy, without fetching their files again; a CV just
 * read brings the profile it added to along. Only asks the API while a CV
 * waits on a reading. Returns the list.
 */
export async function refreshReadings(): Promise<AccountData['resumes']> {
  const cached = await readCached('resumes')
  if (!cached?.some((r) => waitingOnUs(r.status))) return get('resumes')
  const fresh = new Map((await api.listResumes()).map((r) => [r.id, r]))
  let read = false
  const list = await enqueue('resumes', async () => {
    const current = (await readCached('resumes')) ?? []
    const next = current.map((v) => {
      const r = fresh.get(v.id)
      if (!r || (r.status ?? undefined) === v.status) return v
      if (r.status === 'done') read = true
      return { ...v, status: r.status ?? undefined, tags: r.tags }
    })
    await session().set({ resumes: next })
    return next
  })
  if (read) await enqueue('profile', () => load('profile'))
  return list
}

const watching = new Map<string, Promise<ResumeStatus | undefined>>()

/**
 * Follows one uploaded CV while our backend reads it, keeping the session
 * copy and the profile current. Resolves with where it stands: done, failed,
 * pending (read once the server has AI), or learning when it took longer
 * than we watch. One watch per CV, however many callers ask.
 */
export function awaitReading(resumeId: string): Promise<ResumeStatus | undefined> {
  const known = watching.get(resumeId)
  if (known) return known
  const watch = (async () => {
    const until = Date.now() + READ_WATCH_MS
    for (;;) {
      const status = (await refreshReadings()).find((r) => r.id === resumeId)?.status
      if (status !== 'learning' || Date.now() > until) return status
      await new Promise((r) => setTimeout(r, READ_POLL_MS))
    }
  })().finally(() => watching.delete(resumeId))
  watching.set(resumeId, watch)
  return watch
}

/** Looks again at the CVs waiting on a reading, and follows the ones being read. */
export async function followReadings(): Promise<void> {
  const list = await refreshReadings()
  await Promise.all(list.filter((r) => r.status === 'learning').map((r) => awaitReading(r.id)))
}

// ---------- CVs our backend makes ----------
// A CV built from the profile or tailored for a job is made by the API (its
// content, never a PDF); the session copy takes it as the API has it.

/** Takes a CV the API made or changed into the session copy (replacing it by id, else last). */
export async function takeResume(r: Resume | ResumeDetail): Promise<ResumeVariant> {
  const variant = await fromResume(r)
  await enqueue('resumes', async () => {
    const current = (await readCached('resumes')) ?? []
    const next = current.some((v) => v.id === r.id) ? current.map((v) => (v.id === r.id ? variant : v)) : [...current, variant]
    await session().set({ resumes: next })
  })
  return variant
}

const WRITE_POLL_MS = 3000
/** How long one watch on a tailored CV lasts: our AI makes three calls. */
const WRITE_WATCH_MS = 5 * 60_000

/**
 * Follows a tailored CV while our backend writes it, then takes it into the
 * session copy with its content. Resolves with the CV: without `status` once
 * written (it then needs drawing), `failed`, or still `writing` when it took
 * longer than we watch.
 */
export async function awaitWriting(resumeId: string): Promise<ResumeVariant> {
  const until = Date.now() + WRITE_WATCH_MS
  for (;;) {
    const r = await api.getResume(resumeId)
    if (r.status !== 'writing' || Date.now() > until) return takeResume(r)
    await new Promise((done) => setTimeout(done, WRITE_POLL_MS))
  }
}

export function onChange<K extends Key>(key: K, cb: (value: AccountData[K]) => void): () => void {
  const listener = (changes: { [k: string]: chrome.storage.StorageChange }, area: string) => {
    if (area === 'session' && changes[key]) cb((changes[key].newValue as AccountData[K] | undefined) ?? accountDefaults()[key])
  }
  chrome.storage.onChanged.addListener(listener)
  return () => chrome.storage.onChanged.removeListener(listener)
}

/** Forgets the session copy (sign-out). The data itself stays in the API. */
export async function clear(): Promise<void> {
  await session().remove([...(Object.keys(accountDefaults()) as Key[]), META, APPLY])
}

// ---------- batch apply: answers in flight ----------
// What the form held when submit was pressed, and a "sent" the API couldn't
// take yet. Answers are account data, so they live in the session copy (memory
// only, gone at sign-out), never in device storage.

/** A submission the API hasn't recorded yet: retried first on Resume. */
export type PendingOutcome = { itemId: string; outcome: ApplyOutcomeInput }
type ApplyInFlight = { snapshots?: Record<string, SubmitSnapshot>; pending?: PendingOutcome | null }

async function readApply(): Promise<ApplyInFlight> {
  return ((await session().get(APPLY))[APPLY] as ApplyInFlight | undefined) ?? {}
}
const writeApply = async (patch: ApplyInFlight) => session().set({ [APPLY]: { ...(await readApply()), ...patch } })

export async function saveSubmitSnapshot(itemId: string, snapshot: SubmitSnapshot): Promise<void> {
  const { snapshots = {} } = await readApply()
  await writeApply({ snapshots: { ...snapshots, [itemId]: snapshot } })
}

/** The snapshot for this item, removed as it is read. */
export async function takeSubmitSnapshot(itemId: string): Promise<SubmitSnapshot | null> {
  const { snapshots = {} } = await readApply()
  const snap = snapshots[itemId] ?? null
  if (snap) {
    const { [itemId]: _, ...rest } = snapshots
    await writeApply({ snapshots: rest })
  }
  return snap
}

export async function getPendingOutcome(): Promise<PendingOutcome | null> {
  return (await readApply()).pending ?? null
}

export const setPendingOutcome = (pending: PendingOutcome | null) => writeApply({ pending })

/** Drops everything in flight (the run ended). */
export const clearApplyInFlight = () => session().remove(APPLY)

/**
 * Right after sign-in: what was answered before signing in (the first-run
 * questions) goes up. A new account takes the draft profile as it is; an
 * existing one keeps its own and only gains the job search it didn't have.
 */
export async function flushDraft(): Promise<void> {
  const { draft } = await readMeta()
  const drafted = await readCached('profile')
  await clear()
  if (!draft || !drafted) return
  const server = await records.profile.load()
  const local = normalizeProfile(drafted)
  const merged = server.version === undefined ? local : { ...server.value, jobSearch: server.value.jobSearch ?? local.jobSearch }
  try {
    const saved = await records.profile.save(server.value, merged, server.version)
    await session().set({ profile: saved.value })
    await writeMeta({ profileVersion: saved.version })
  } catch (e) {
    if (!(e instanceof ApiFailure)) throw e
    console.warn('Could not save the first-run answers:', e.code)
  }
}
