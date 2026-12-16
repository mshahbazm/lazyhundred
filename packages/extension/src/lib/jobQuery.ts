// The Jobs tab's filters → the API's job query, and the session cache of the
// list's first page. Pure mapping plus a thin cache over lib/store.ts's
// session area; no React here.

import type { JobCategory, JobFilters, ListJobsQuery } from '@lazyhundred/shared'
import { currencyOfCountry } from '@lazyhundred/shared/currency'
import * as store from './store'
import type { JobFilterPrefs, JobListItem, JobSearch, JobsCacheEntry, SessionStorage } from './types'

/** The kinds of work searched: picked in the filters, else the saved search's. */
export function activeCategories(search: JobSearch | undefined, prefs: JobFilterPrefs): JobCategory[] {
  return prefs.categories ?? search?.categories ?? []
}

/** The saved search's role words, unless the person removed them. */
export function activeRole(search: JobSearch | undefined, prefs: JobFilterPrefs): string | undefined {
  return prefs.keywords || (prefs.ignoreRole ? undefined : search?.role?.trim() || undefined)
}

/**
 * The currency a minimum pay starts in: US dollars, what remote jobs and jobs
 * abroad mostly pay in; the person's own country's only for a local search
 * (no remote, and no job location but their country). Saved on the minimum
 * when it is set, so it never changes under the amount.
 */
export function defaultPayCurrency(search: JobSearch | undefined, prefs: JobFilterPrefs): string {
  const home = search?.country
  const local =
    !!home && prefs.workplace.length > 0 && !prefs.workplace.includes('REMOTE') && prefs.locations.every((l) => l === home)
  return (local && currencyOfCountry(home)) || 'USD'
}

/** The currency the minimum pay is in: the one saved with it, else (a minimum saved before currencies) the default. */
export const minPayCurrency = (search: JobSearch | undefined, prefs: JobFilterPrefs, minPay: NonNullable<JobFilterPrefs['minPay']>): string =>
  minPay.currency ?? defaultPayCurrency(search, prefs)

/**
 * The filters for GET /v1/jobs. Only set fields are sent,
 * in a fixed order, so the same choices always give the same cache key.
 */
export function toJobFilters(search: JobSearch | undefined, prefs: JobFilterPrefs): Partial<JobFilters> {
  const categories = activeCategories(search, prefs)
  const role = activeRole(search, prefs)
  const f: Partial<JobFilters> = {}
  if (categories.length) f.category = categories
  if (role) f.q = role.slice(0, 200).trim() // the API's maximum
  if (prefs.workplace.length) f.workplaceType = prefs.workplace
  // I live in takes in jobs open worldwide too (server: applicantTokens).
  if (prefs.applicants === 'mine' && search?.country) f.from = search.country
  if (prefs.locations.length) f.location = prefs.locations.slice(0, 50) // the API's maximum
  if (prefs.seniority.length) f.seniority = prefs.seniority
  if (prefs.employmentType.length) f.employmentType = prefs.employmentType
  if (prefs.minPay) {
    f.minPay = prefs.minPay.amount
    f.payUnit = prefs.minPay.unit
    f.payCurrency = [minPayCurrency(search, prefs, prefs.minPay)] // amounts aren't converted
  } else if (prefs.hasPay) f.hasPay = true
  if (prefs.postedWithinDays) f.postedWithinDays = prefs.postedWithinDays
  if (prefs.visa) f.visaSponsorship = 'yes'
  if (prefs.maxExperienceYears !== null) f.maxExperienceYears = prefs.maxExperienceYears
  if (prefs.languages.length) f.language = prefs.languages.slice(0, 20) // the API's maximum
  // Agencies and staffing firms out; employers we couldn't classify stay in. A named list
  // overrides the API's default of leaving AI-training marketplaces out, so it names them when wanted.
  if (prefs.hideAgencies) f.employerKind = prefs.includeMarketplaces ? ['direct', 'unknown', 'marketplace'] : ['direct', 'unknown']
  else if (prefs.includeMarketplaces) f.includeMarketplaces = true
  return f
}

// Same small page for every plan. Without a query, prefer profile matches.
export function toListQuery(search: JobSearch | undefined, prefs: JobFilterPrefs): Partial<ListJobsQuery> {
  const filters = toJobFilters(search, prefs)
  return { ...filters, limit: 15, sort: prefs.sort === 'relevance' && !filters.q ? 'forYou' : prefs.sort }
}

// ---------- the cache: the first page per query, this browser session ----------
// Best effort throughout: a cache that can't be read or written (the session
// area is small and shared with the account copy) is a cache miss, never an
// error on screen.

/** Shown as is, no refetch. */
const FRESH_MS = 2 * 60_000
/** Shown at once, refetched behind it; older entries are dropped. */
const KEEP_MS = 10 * 60_000
const MAX_KEYS = 6

export const cacheKey = (query: Partial<ListJobsQuery>) => JSON.stringify(query)

/** Who is signed in now, or null. Entries belong to one account. */
export async function currentUser(): Promise<string | null> {
  return (await store.get('auth').catch(() => null))?.userId ?? null
}

async function readCache(): Promise<SessionStorage['jobsCache'] | null> {
  try {
    return await store.getSession('jobsCache')
  } catch {
    return null
  }
}

async function writeCache(cache: SessionStorage['jobsCache']): Promise<void> {
  try {
    await store.setSession('jobsCache', cache)
  } catch (e) {
    console.warn('[shortlisted] jobs cache not saved:', e)
  }
}

/**
 * The cached first page for this key, and whether it is fresh enough not to
 * refetch.
 */
export async function readJobsCache(key: string): Promise<{ entry: JobsCacheEntry; fresh: boolean } | null> {
  const [cache, user] = await Promise.all([readCache(), currentUser()])
  if (!cache || !user || cache.user !== user) return null
  const entry = cache.entries[key]
  if (!entry) return null
  const age = Date.now() - entry.at
  if (age > KEEP_MS || age < 0) return null
  return { entry, fresh: age < FRESH_MS }
}

// The cache is read, changed and written back; one change at a time, so a
// save or hide can't be overwritten by a list write that read the cache first.
let queue: Promise<unknown> = Promise.resolve()
function oneAtATime<T>(change: () => Promise<T>): Promise<T> {
  const run = queue.then(change, change)
  queue = run.catch(() => undefined)
  return run
}

/**
 * Keeps a first page fetched for `user`, from a fetch begun at `startedAt`.
 * Dropped when that person is no longer the one signed in (the answer came
 * back after sign-out or a switch), or when a save or hide changed the cached
 * jobs after the fetch began (it would bring a hidden job back).
 */
export const writeJobsCache = (key: string, entry: JobsCacheEntry, user: string, startedAt: number): Promise<void> =>
  oneAtATime(async () => {
    const [cache, now] = await Promise.all([readCache(), currentUser()])
    if (now !== user) return
    const mine: SessionStorage['jobsCache'] = cache && cache.user === user ? cache : { user, plan: null, entries: {} }
    if (mine.editedAt !== undefined && startedAt < mine.editedAt) return
    const t = Date.now()
    const kept = Object.entries({ ...mine.entries, [key]: entry })
      .filter(([, e]) => t - e.at <= KEEP_MS)
      .sort(([, a], [, b]) => b.at - a.at)
      .slice(0, MAX_KEYS)
    await writeCache({ ...mine, entries: Object.fromEntries(kept) })
  })

/** Changes the cached copies of jobs (saved, hidden) so the list agrees with what just happened. */
export const editCachedJobs = (edit: (items: JobListItem[]) => JobListItem[]): Promise<void> =>
  oneAtATime(async () => {
    const cache = await readCache()
    if (!cache) return
    const entries = Object.fromEntries(Object.entries(cache.entries).map(([k, e]) => [k, { ...e, items: edit(e.items) }]))
    await writeCache({ ...cache, entries, editedAt: Date.now() })
  })

/**
 * Records the plan the cache belongs to. A different plan shows different
 * jobs, so a change empties the cache; returns true when that happened.
 */
export const notePlan = (plan: string, user: string): Promise<boolean> =>
  oneAtATime(async () => {
    const [cache, now] = await Promise.all([readCache(), currentUser()])
    if (now !== user) return false
    // The first write for this person: the plan is recorded from the start.
    if (!cache || cache.user !== user) {
      await writeCache({ user, plan, entries: {} })
      return false
    }
    if (cache.plan === plan) return false
    const changed = cache.plan !== null
    // Keeps editedAt: a fetch that began before a save or hide must still not overwrite it.
    await writeCache({ ...cache, plan, entries: changed ? {} : cache.entries })
    return changed
  })
