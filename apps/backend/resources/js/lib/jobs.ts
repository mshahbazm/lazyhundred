/**
 * The Jobs page's filters as they live in the address (so a search can be shared and survives a
 * reload). The server reads the same address (handlers/jobpages addressQuery).
 *
 * The address keeps API names where it can; several values are one comma-separated string
 * (`?category=tech,sales`). Anything unreadable in a pasted link is dropped, never an error.
 *
 * The value lists repeat the server's (types/jobs.ts); `satisfies` makes typecheck fail when a
 * type there changes.
 */
import type {
  JobCategory,
  JobEmploymentType,
  JobSeniority,
  JobWorkplaceType,
  LocationRegion,
  SavedSearch,
} from '@/types/jobs'
import { readCookie, writeCookie } from './cookies'
import { guessedCountry } from './places'

const list = <T extends string>(values: Record<T, true>) => Object.keys(values) as T[]

export const CATEGORIES = list({
  sales: true,
  marketing: true,
  support: true,
  finance: true,
  admin: true,
  design: true,
  tech: true,
  engineering: true,
  other: true,
} satisfies Record<JobCategory, true>)
export const WORKPLACES = list({ REMOTE: true, HYBRID: true, ONSITE: true } satisfies Record<JobWorkplaceType, true>)
export const SENIORITIES = list({
  intern: true,
  entry: true,
  mid: true,
  senior: true,
  lead: true,
  executive: true,
} satisfies Record<JobSeniority, true>)
export const EMPLOYMENT_TYPES = list({
  FULL_TIME: true,
  PART_TIME: true,
  CONTRACTOR: true,
  TEMPORARY: true,
  INTERN: true,
  PER_DIEM: true,
  VOLUNTEER: true,
  OTHER: true,
} satisfies Record<JobEmploymentType, true>)
export const REGIONS = list({
  EUROPE: true,
  LATAM: true,
  APAC: true,
  AFRICA: true,
  MENA: true,
  EMEA: true,
  NORTH_AMERICA: true,
} satisfies Record<LocationRegion, true>)

/** The units the pay filter offers (the API knows DAY and WEEK too; few jobs use them). */
export const PAY_UNITS = ['HOUR', 'MONTH', 'YEAR'] as const
export type PayUnit = (typeof PAY_UNITS)[number]
/** Where "At least" starts in each unit. */
export const PAY_START: Record<PayUnit, number> = { HOUR: 5, MONTH: 1000, YEAR: 40_000 }
export const POSTED_WITHIN = [1, 3, 7, 30] as const
export const MAX_EXPERIENCE = [0, 1, 2, 3, 5, 10] as const
/** What most remote jobs pay in; offered besides the person's own country's currency. */
export const COMMON_CURRENCIES = ['USD', 'EUR', 'GBP']

/** The filters in the address. Lists are comma-separated; unset means "any". */
export type JobsSearch = {
  q?: string
  /** Original words when part of the search became filters. Only q goes to the directory. */
  phrase?: string
  /** Inferred filters still controlled by edits to the phrase. */
  auto?: string
  /** Unset = the best match for the words (q), by meaning too; newest = newest first. With no words it is newest too,
   * unless best: then, with "for me" on, the person's matches best fit first. */
  sort?: 'newest' | 'best'
  /** 'off' = no profile matches first. */
  forMe?: 'off'
  category?: string
  workplaceType?: string
  seniority?: string
  employmentType?: string
  /** I live in: jobs open to applicants from this country (ISO alpha-2), worldwide jobs included. */
  from?: string
  /** Job location: REMOTE, regions and countries (ISO alpha-2), any of them. */
  location?: string
  /** Only jobs that state pay. */
  hasPay?: true
  minPay?: number
  payUnit?: PayUnit
  payCurrency?: string
  postedWithinDays?: number
  visa?: true
  maxExperienceYears?: number
  language?: string
  /** Languages I speak (ISO 639-1): jobs whose required spoken languages are all among them. */
  speaks?: string
  hideAgencies?: true
  /** AI-training marketplaces' gigs (Mercor), which the API leaves out unless asked. */
  marketplaces?: true
  hideDuplicates?: true
  /** One employer's jobs (a job page's "See all jobs at …"): its id. */
  employer?: string
}

export const INFERRED_FILTERS = [
  'workplaceType',
  'seniority',
  'employmentType',
  'location',
  'from',
  'minPay',
  'postedWithinDays',
  'visa',
  'hideAgencies',
] as const satisfies readonly (keyof JobsSearch)[]

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const text = (v: unknown, max: number) => (typeof v === 'string' && v.trim() ? v.trim().slice(0, max) : undefined)
const yes = (v: unknown) => (v === true || v === 'true' ? (true as const) : undefined)
const oneOf = <T extends string | number>(values: readonly T[], v: unknown): T | undefined =>
  values.find((x) => String(x) === String(v))

/** A comma-separated list kept to known values (or to values of a shape), at most `max`. */
function csv(v: unknown, keep: (item: string) => string | undefined, max: number): string | undefined {
  const raw = Array.isArray(v) ? v.join(',') : typeof v === 'string' ? v : ''
  const items = [
    ...new Set(
      raw
        .split(',')
        .map((s) => keep(s.trim()))
        .filter((s): s is string => !!s),
    ),
  ].slice(0, max)
  return items.length ? items.join(',') : undefined
}
const fromList = (values: readonly string[]) => (s: string) => values.find((x) => x === s)
const code = (length: number, upper: boolean) => (s: string) => {
  if (!new RegExp(`^[A-Za-z]{${length}}$`).test(s)) return undefined
  return upper ? s.toUpperCase() : s.toLowerCase()
}

/** The remote choice of Job location (the API's `location=REMOTE`). */
export const REMOTE_LOCATION = 'REMOTE'
const locationToken = (s: string) => {
  const v = s.toUpperCase()
  return v === REMOTE_LOCATION || (REGIONS as string[]).includes(v) ? v : code(2, true)(s)
}

/** Reads the address's query into filters: anything unknown or malformed is dropped. */
export function readJobsSearch(raw: Record<string, unknown>): JobsSearch {
  const minPay = Number(raw.minPay)
  const payUnit = oneOf(PAY_UNITS, raw.payUnit)
  const payCurrency = csv(raw.payCurrency, code(3, true), 1)
  const pay =
    Number.isFinite(minPay) && minPay > 0 && payUnit && payCurrency
      ? { minPay: Math.min(Math.floor(minPay), 100_000_000), payUnit, payCurrency }
      : {}
  const phrase = text(raw.phrase, 200)
  const search: JobsSearch = {
    phrase,
    auto: phrase ? csv(raw.auto, fromList(INFERRED_FILTERS), INFERRED_FILTERS.length) : undefined,
    q: text(raw.q, 200),
    sort: raw.sort === 'newest' || raw.sort === 'posted' ? 'newest' : raw.sort === 'best' ? 'best' : undefined,
    forMe: raw.forMe === 'off' ? 'off' : undefined,
    category: csv(raw.category, fromList(CATEGORIES), CATEGORIES.length),
    workplaceType: csv(raw.workplaceType, fromList(WORKPLACES), WORKPLACES.length),
    seniority: csv(raw.seniority, fromList(SENIORITIES), SENIORITIES.length),
    employmentType: csv(raw.employmentType, fromList(EMPLOYMENT_TYPES), EMPLOYMENT_TYPES.length),
    from: csv(raw.from, code(2, true), 1),
    // Links from before Job location had regions and countries apart.
    location: csv([raw.location, raw.region, raw.country].filter(Boolean).join(','), locationToken, 50),
    ...pay,
    hasPay: 'minPay' in pay ? undefined : yes(raw.hasPay),
    postedWithinDays: oneOf(POSTED_WITHIN, raw.postedWithinDays),
    visa: yes(raw.visa),
    maxExperienceYears: oneOf(MAX_EXPERIENCE, raw.maxExperienceYears),
    language: csv(raw.language, code(2, false), 20),
    speaks: csv(raw.speaks, code(2, false), 20),
    hideAgencies: yes(raw.hideAgencies),
    marketplaces: yes(raw.marketplaces),
    hideDuplicates: yes(raw.hideDuplicates),
    employer: typeof raw.employer === 'string' && UUID.test(raw.employer) ? raw.employer.toLowerCase() : undefined,
  }
  // Only what is set, so equal searches are equal addresses and equal cache keys.
  return Object.fromEntries(Object.entries(search).filter(([, v]) => v !== undefined)) as JobsSearch
}

/** A comma-separated filter as a list. */
export const split = <T extends string = string>(v: string | undefined): T[] => (v ? (v.split(',') as T[]) : [])
/** A list back into the address (undefined when empty, so the filter goes away). */
export const join = (values: readonly string[]): string | undefined => (values.length ? values.join(',') : undefined)

/**
 * The filters the person's saved job search (onboarding: kinds of work, a role in their own words,
 * where they live) stands for, as the extension's Jobs tab seeds them: those kinds of work, the
 * role as search words, and jobs open to their country. Empty when they saved none.
 */
export function initialJobsSearch(saved: SavedSearch): JobsSearch {
  // A cookie has already been applied by the server or the link. A bare history entry stays bare.
  if (readCookie(SEARCH_COOKIE) !== undefined) return {}
  const legacy = lastJobsSearch()
  if (legacy) return legacy
  return readJobsSearch({ category: saved.categories.join(','), q: saved.role, from: homeCountryOf(saved) })
}

/** The board's last search, read by its server too (jobpages.SearchCookie): its address's query. */
const SEARCH_COOKIE = 'jobs_search'
/** Where it was kept before the server read it: read once, then moved. */
const OLD_SEARCH_KEY = 'lazyhundred.jobs.search'

/**
 * The Jobs page's last filters on this browser (a device preference, like the extension's): null
 * when it was never opened here, so the saved job search seeds it once and the person's own choices,
 * none included, are what a reload brings back.
 */
export function lastJobsSearch(): JobsSearch | null {
  try {
    const kept = readCookie(SEARCH_COOKIE)
    if (kept !== undefined) return readJobsSearch(Object.fromEntries(new URLSearchParams(kept)))
    const old = localStorage.getItem(OLD_SEARCH_KEY)
    return old === null ? null : readJobsSearch(JSON.parse(old) as Record<string, unknown>)
  } catch {
    return null
  }
}

export function jobsQuery(search: JobsSearch): string {
  return new URLSearchParams(Object.entries(search).map(([k, v]) => [k, String(v)])).toString()
}

/** Keeps the search for the next arrival here; the server opens a load of the bare board on it. */
export function rememberJobsSearch(search: JobsSearch, delayHours: number): void {
  // Keep a lock-only window in its explicit URL, never on the next bare Jobs link.
  if (search.postedWithinDays && search.postedWithinDays * 24 <= delayHours) {
    search = { ...search }
    delete search.postedWithinDays
    if (split(search.auto).includes('postedWithinDays')) {
      delete search.phrase
      delete search.auto
    }
  }
  // A query string is cookie-safe as it is (URLSearchParams escapes all but letters, digits, *-._ = & + %).
  writeCookie(SEARCH_COOKIE, jobsQuery(search))
  try {
    localStorage.removeItem(OLD_SEARCH_KEY)
  } catch {
    // Storage blocked: nothing was kept there either.
  }
}

/**
 * The country the person lives in: what their profile's job search says, else our guess from this
 * browser's time zone (for "Open to …" and the first filters).
 */
export function homeCountryOf(saved: SavedSearch): string | undefined {
  return /^[A-Z]{2}$/.test(saved.country) ? saved.country : guessedCountry()
}
