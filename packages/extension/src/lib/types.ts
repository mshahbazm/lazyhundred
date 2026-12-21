// The extension's data model: device data (DeviceStorage, chrome.storage.local)
// and the shapes of the account data it reads from the API (AccountData). The
// profile itself lives in @lazyhundred/shared (the API owns it) and is
// re-exported here so extension code keeps one import.
//
// The one rule that outlives any refactor: stored data is versioned and
// migrated on READ (normalizeProfile / normalizeSettings). Extend the
// normalizer; never write a destructive migration.

export * from '@lazyhundred/shared/profile'
import type {
  CvContent,
  FailReason,
  FormQuestionType,
  JobCategory,
  JobEmploymentType,
  JobSeniority,
  JobSort,
  EarlyAccess,
  JobSummary,
  JobWorkplaceType,
  LocationRegion,
  NeedsYouReason,
  ResumeStatus,
} from '@lazyhundred/shared'
import type { Profile } from '@lazyhundred/shared/profile'
import { emptyProfile } from '@lazyhundred/shared/profile'

// ---------- Answer bank ----------

export type AnswerType = 'text' | 'select' | 'boolean' | 'number'

export interface BankAnswer {
  id: string
  answeredForJobUrl?: string // context of the actual saved answer
  exactQuestion?: string // explicitly saved question; excludes legacy AI aliases
  questionNorm: string // normalized text used for matching
  questionRaw: string[] // every phrasing seen
  answer: string // exactly what the user wrote — the truth source
  /** Our backend's polished phrasing of `answer` (same facts, clean sentence), written after a save; filling prefers it. */
  polished?: string
  answerType: AnswerType
  timesUsed: number
  lastUsedAt: number
  sourceJobUrls: string[]
}

export interface PendingQuestion {
  id: string
  questionRaw: string
  fieldCtx: string // e.g. "textarea, required, Greenhouse"
  /** The kind of field it was on the page, so the person's AI can answer it in the right shape. */
  type?: FormQuestionType
  /** An option field's visible choices. */
  options?: string[]
  jobUrl: string
  capturedAt: number
}

// ---------- Resumes ----------

export interface ResumeVariant {
  id: string
  label: string // "AI Engineer", "Full-stack"
  fileName: string
  tags: string[]
  /** Where our backend is with this CV (ResumeStatus): reading an UPLOADED
   *  one (pending, learning, done, failed), or writing a tailored one
   *  (writing, then none, or failed). Only the server sets it: lib/account's
   *  awaitReading and awaitWriting follow it. */
  status?: ResumeStatus
  isDefault: boolean
  createdAt: number
  source: 'uploaded' | 'generated'
  templateId?: string // design template the PDF is drawn with (generated only; @lazyhundred/cv)
  /** The uploaded CV this one was built from: editing that upload opens this CV. */
  rebuiltFrom?: string
  /** The PDF bytes; '' while a generated CV has none yet (our backend wrote
   *  it, for the person or their AI app): lib/account/cvs draws it first. */
  dataBase64: string
  /** A generated CV's content (which work, skills and words it shows, all
   *  from the profile), to draw it and re-edit it. */
  content?: CvContent
}

/** A generated CV that has its content but no PDF yet: drawn before it is used. */
export const needsDrawing = (r: ResumeVariant): boolean =>
  r.source === 'generated' && !!r.content && !r.dataBase64 && !r.status

/** A CV that can go with an application: it has its PDF, or can be drawn now. */
export const cvUsable = (r: ResumeVariant): boolean => !!r.dataBase64 || needsDrawing(r)

// ---------- Applications ----------

export interface ApplicationRecord {
  id: string
  jobUrl: string
  company: string
  title: string
  ats: string
  appliedAt: number
  resumeId?: string
  status: 'applied' | 'interviewing' | 'rejected' | 'offer'
  notes?: string
}


// ---------- Settings ----------
// How this browser's extension behaves. Never account data, and never anything
// about AI: the extension holds none (all of it is the backend's).

export interface Settings {
  onboarded?: boolean
  /** UI language (i18n/locale.ts code). Unset = follow the browser language. */
  locale?: string
  /**
   * Watch every site for job application forms, not just the ATS platforms we
   * ship adapters for. UNSET MEANS ON — recognising applications anywhere is
   * the product doing its job, so it needs no opt-in. Only an explicit `false`
   * (the Settings switch) narrows us back to the known job boards.
   */
  detectEverywhere?: boolean
  /** Notices on the job list the person closed (`match`, `early`). */
  dismissed?: string[]
}

// ---------- Failures the person sees ----------
// The extension's own few failures (reading a file the person picked) carry a
// code, never an English sentence: the code is worded at display time in the
// person's language (i18n/failure.ts). Failures from our API are `ApiFailure`
// (lib/api.ts), with the API's own codes.

export type FailureCode =
  | 'fileUnreadable'
  | 'imageFailed'
  | 'unknown' // anything else; `detail` holds what it said

/** A failure as plain data: safe to send between contexts. `detail` is
 *  technical text that isn't for the person, shown after the sentence. */
export interface FailureInfo {
  code: FailureCode
  detail?: string
  /** Set when it was a failure from our API: its code, worded by the reader (`apiFailures`). */
  api?: string
}

export class Failure extends Error {
  readonly code: FailureCode
  readonly detail?: string
  constructor(code: FailureCode, extra: Omit<FailureInfo, 'code'> = {}) {
    super(extra.detail ? `${code}: ${extra.detail}` : code)
    this.name = 'Failure'
    this.code = code
    this.detail = extra.detail
  }

  info(): FailureInfo {
    return { code: this.code, detail: this.detail }
  }
}

/** Any thrown value as a `FailureInfo`, for sending it on. A `Failure` keeps
 *  its code; anything else becomes `unknown` with its own message, which is
 *  shown as it was. */
export function toFailureInfo(e: unknown): FailureInfo {
  if (e instanceof Failure) return e.info()
  // An ApiFailure (lib/api.ts), matched by name: keep its code so the other side can word it.
  if (e instanceof Error && e.name === 'ApiFailure') {
    const code = (e as { code?: unknown }).code
    if (typeof code === 'string') return { code: 'unknown', api: code, detail: e.message }
  }
  return { code: 'unknown', detail: e instanceof Error ? e.message : String(e) }
}

/** Whether the person has a profile to work from: a headline, or some work,
 *  schooling or skills. The sign-in name and email alone don't count, which
 *  is why this isn't the shared `hasProfileContent`. Home and the CVs tab use
 *  it to choose between "start with your CV" and everything else. */
export function profileStarted(p: Profile): boolean {
  return Boolean(p.headline.trim() || p.work.length || p.education.length || p.skills.length)
}

export const defaultSettings = (): Settings => ({})

// Settings keys from removed features. The account fields (session token,
// email, cache owner) are from a version that had one; the `ai*` keys and the
// per-provider key/model pairs are from when the extension called the person's
// own AI (all AI is the backend's now); `finderUrl` and `cloudUrl` are older
// still. Stripped on read so settings carried across any of those versions
// land clean, and so no old AI key or bearer token sits in storage.
const LEGACY_SETTINGS_KEYS = [
  'cloudToken', 'accountEmail', 'dataOwner', 'aiMiniModel',
  'aiProvider', 'finderUrl', 'cloudUrl',
  'anthropicKey', 'anthropicModel', 'openaiKey', 'openaiModel',
  'ollamaEndpoint', 'ollamaModel', 'customEndpoint', 'customModel', 'customKey',
  'aiEndpoint', 'aiKey', 'aiModel', 'aiProbe', // the person's own AI; the backend's AI replaced it
  'signedUpAt', // the old mailing-list signup; accounts replaced it
  'onboardingDoor', // the old welcome wizard's CV/no-CV door; the backend reads CVs now
]

export function normalizeSettings(raw: unknown): Settings {
  const s = { ...defaultSettings(), ...(raw && typeof raw === 'object' ? (raw as object) : {}) } as Settings &
    Record<string, unknown>
  for (const k of LEGACY_SETTINGS_KEYS) delete s[k]
  return s
}

// ---------- Storage shape ----------

/**
 * The signed-in account. The token is a session token for our API, sent as
 * `Authorization: Bearer` by lib/api.ts. Null =
 * signed out: the panel shows the first-run screens.
 */
export interface AuthState {
  token: string
  userId: string
  email: string
  name: string
}

/**
 * What this browser keeps for itself, in chrome.storage.local (lib/store.ts):
 * the session token, device settings, and working material. Never the person's
 * account data: that lives in the API (see AccountData).
 */
export interface DeviceStorage {
  /** Signed-in account, or null. See AuthState. */
  auth: AuthState | null
  /** Offline sign-out. Only used to revoke the previous session on reconnect. */
  pendingSignOut: string | null
  settings: Settings
  /** Transient UI navigation hint ('profile' → the Profile tab). */
  pendingNav: string
  /** The batch apply run in progress (Apply tab → Start), or null. See ApplyBatchState. */
  applyBatch: ApplyBatchState | null
  /** The Jobs tab's filter choices on this browser. See JobFilterPrefs. */
  jobFilters: JobFilterPrefs
}

export const deviceDefaults = (): DeviceStorage => ({
  auth: null,
  pendingSignOut: null,
  settings: defaultSettings(),
  pendingNav: '',
  applyBatch: null,
  jobFilters: defaultJobFilters(),
})

/**
 * The person's account data. The API is the truth; lib/account/ reads and
 * writes it there and keeps this browser session's copy in memory.
 */
export interface AccountData {
  profile: Profile
  answerBank: BankAnswer[]
  pendingQuestions: PendingQuestion[]
  resumes: ResumeVariant[]
  applications: ApplicationRecord[]
}

export const accountDefaults = (): AccountData => ({
  profile: emptyProfile(),
  answerBank: [],
  pendingQuestions: [],
  resumes: [],
  applications: [],
})


export function base64ToBytes(base64: string): Uint8Array {
  const bin = atob(base64)
  const bytes = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
  return bytes
}

export function bytesToBase64(data: ArrayBuffer): string {
  const bytes = new Uint8Array(data)
  let bin = ''
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  return btoa(bin)
}

// ---------- Batch apply (Apply tab → Start; background/batch.ts) ----------

export type ApplyResult = 'submitted' | 'skipped' | 'needs_you' | 'failed'
export type ApplyPauseReason = 'person' | 'tab_closed' | 'left_page' | 'extension_restarted' | 'offline'

/** The most jobs one Start runs. */
export const APPLY_BATCH_MAX = 25

/**
 * A batch apply run: prepared applications opened one after another in one
 * apply tab (plus one preloaded tab for the next job). Kept in
 * chrome.storage.local so it survives the service worker sleeping and the
 * browser restarting ("Continue applying: 7 of 20?"). Only ids and tab
 * bookkeeping: the plans themselves stay in the API.
 */
export interface ApplyBatchState {
  /** A paused submission may only be resumed by the person who started it. */
  userId?: string
  /** Prepared-application ids, in order. */
  ids: string[]
  /** The one being applied to now. */
  index: number
  windowId: number
  /** The apply tab. */
  tabId: number | null
  /** The background tab holding the next job, already loaded. */
  nextTabId: number | null
  /** Which id the background tab holds. */
  nextId?: string | null
  paused: boolean
  pauseReason?: ApplyPauseReason
  /** When the person pressed the site's own submit on the current job. Set until a thank-you page, a clear refusal, or the person's answer settles it. */
  submitClickedAt?: number
  /** The host the current job's page settled on; leaving it pauses the run. */
  landedHost?: string
  /** When the current job's page first loaded (redirects right after still count as landing). */
  landedAt?: number
  /** The job's path on that host: another page on the same site (another job on the board) is leaving. */
  landedPath?: string
  /** An outcome the API hasn't taken yet (ids and reasons only; a send's answers wait in the session copy). Resume retries it first. */
  unsaved?: UnsavedOutcome
  /** Submit was pressed on this job and nothing settled it: the person is asked whether it went through before anything else. */
  unsure?: string
  /** The job's page had no form: the next page on the same site lands afresh (an Apply button elsewhere). */
  reland?: boolean
  results: Record<string, ApplyResult>
  startedAt: number
}

/** An outcome to send again: never the answers themselves (those are account data). */
export type UnsavedOutcome = { itemId: string } & (
  | { outcome: 'submitted' }
  | { outcome: 'skipped' }
  | { outcome: 'needs_you'; reason: NeedsYouReason }
  | { outcome: 'failed'; reason: FailReason }
)

// ---------- Jobs tab filters (device preference) and list cache (session) ----------

/** Pay units the filters offer (the API takes DAY and WEEK too; people think in these three). */
export type JobPayUnit = 'HOUR' | 'MONTH' | 'YEAR'
export type JobApplicants = 'mine' | 'any'
/** The remote choice of Job location (the API's `location=REMOTE`). */
export const REMOTE_LOCATION = 'REMOTE'
/** The API's largest `minPay`. */
export const MAX_MIN_PAY = 100_000_000
/** "Posted within" choices, in days. */
export const POSTED_WITHIN = [1, 3, 7, 30] as const
/** "At most N years of experience" choices. */
export const MAX_EXPERIENCE = [0, 1, 2, 3, 5, 10] as const

/**
 * The Jobs tab's filters on this browser. The person's saved search
 * (profile.jobSearch: kinds of work, role, country) seeds the kinds of work,
 * the keywords and "open to my country"; everything here is on top of it.
 * `categories` / `ignoreRole` override the saved search until it changes.
 */
export interface JobFilterPrefs {
  /** Kinds of work picked here; undefined = the saved search's. */
  categories?: JobCategory[]
  /** The saved search's role words were removed from the search. */
  ignoreRole?: boolean
  keywords?: string
  /** Remote / hybrid / on-site; empty = any. */
  workplace: JobWorkplaceType[]
  /**
   * I live in. 'mine': the saved country (API `from`): remote jobs open to it
   * (worldwide ones included), on-site jobs there or in `locations`; 'any': no filter.
   */
  applicants: JobApplicants
  /** Job location (API `location`): REMOTE, regions and countries, any of them. */
  locations: string[]
  seniority: JobSeniority[]
  employmentType: JobEmploymentType[]
  /** Only jobs that state pay (API `hasPay=true`). */
  hasPay: boolean
  /** At least this much, in this currency (ISO 4217; unset = jobQuery's defaultPayCurrency: USD unless the search is local). */
  minPay: { amount: number; unit: JobPayUnit; currency?: string } | null
  postedWithinDays: (typeof POSTED_WITHIN)[number] | null
  /** Only jobs that say they sponsor a work visa. */
  visa: boolean
  maxExperienceYears: (typeof MAX_EXPERIENCE)[number] | null
  /** Posting languages (ISO 639-1). */
  languages: string[]
  /** Leave out recruiting agencies and staffing firms. */
  hideAgencies: boolean
  /** Include AI-training marketplaces' gigs (Mercor), which the API leaves out by default. */
  includeMarketplaces: boolean
  /** relevance (best match) ranks by the role words, so it holds only while a role is searched. */
  sort: JobSort
}

export const defaultJobFilters = (): JobFilterPrefs => ({
  workplace: ['REMOTE'],
  applicants: 'mine',
  locations: [],
  seniority: [],
  employmentType: [],
  hasPay: false,
  minPay: null,
  postedWithinDays: null,
  visa: false,
  maxExperienceYears: null,
  languages: [],
  hideAgencies: false,
  includeMarketplaces: false,
  sort: 'forYou',
})

// The API's values (packages/shared contracts/jobs.ts), spelled out here as
// runtime lists because the contracts are types only; `satisfies Record<…>`
// keeps them complete.
const ONE = true as const
export const JOB_CATEGORY_LIST = Object.keys({
  sales: ONE, marketing: ONE, support: ONE, finance: ONE, admin: ONE, design: ONE, tech: ONE, engineering: ONE, other: ONE,
} satisfies Record<JobCategory, true>) as JobCategory[]
export const WORKPLACE_LIST = Object.keys({ REMOTE: ONE, HYBRID: ONE, ONSITE: ONE } satisfies Record<JobWorkplaceType, true>) as JobWorkplaceType[]
export const SENIORITY_LIST = Object.keys({
  intern: ONE, entry: ONE, mid: ONE, senior: ONE, lead: ONE, executive: ONE,
} satisfies Record<JobSeniority, true>) as JobSeniority[]
export const EMPLOYMENT_LIST = Object.keys({
  FULL_TIME: ONE, PART_TIME: ONE, CONTRACTOR: ONE, TEMPORARY: ONE, INTERN: ONE, PER_DIEM: ONE, VOLUNTEER: ONE, OTHER: ONE,
} satisfies Record<JobEmploymentType, true>) as JobEmploymentType[]
export const REGION_LIST = Object.keys({
  EUROPE: ONE, LATAM: ONE, APAC: ONE, AFRICA: ONE, MENA: ONE, EMEA: ONE, NORTH_AMERICA: ONE,
} satisfies Record<LocationRegion, true>) as LocationRegion[]

/** A Job location choice: REMOTE, a region or a country code. */
const isLocation = (v: unknown): v is string =>
  typeof v === 'string' && (v === REMOTE_LOCATION || REGION_LIST.includes(v as LocationRegion) || /^[A-Z]{2}$/.test(v))

/** Filters saved by any version, made whole and valid; unknown values dropped. */
export function normalizeJobFilters(raw: unknown): JobFilterPrefs {
  const d = defaultJobFilters()
  if (!raw || typeof raw !== 'object') return d
  const r = raw as Record<string, unknown>
  const pick = <T extends string>(v: unknown, allowed: readonly T[]): T[] =>
    Array.isArray(v) ? [...new Set(v.filter((x): x is T => allowed.includes(x as T)))] : []
  const codes = (v: unknown, re: RegExp): string[] =>
    Array.isArray(v) ? [...new Set(v.filter((x): x is string => typeof x === 'string' && re.test(x)))] : []
  const bool = (v: unknown, fallback: boolean) => (typeof v === 'boolean' ? v : fallback)
  const oneOf = <T extends number>(v: unknown, allowed: readonly T[]): T | null => (allowed.includes(v as T) ? (v as T) : null)
  const mp = r.minPay as { amount?: unknown; unit?: unknown; currency?: unknown } | null | undefined
  const minPay =
    mp && typeof mp.amount === 'number' && Number.isInteger(mp.amount) && mp.amount > 0 && mp.amount <= MAX_MIN_PAY && ['HOUR', 'MONTH', 'YEAR'].includes(mp.unit as string)
      ? { amount: mp.amount, unit: mp.unit as JobPayUnit, ...(typeof mp.currency === 'string' && /^[A-Z]{3}$/.test(mp.currency) ? { currency: mp.currency } : {}) }
      : null
  return {
    categories: Array.isArray(r.categories) ? pick(r.categories, JOB_CATEGORY_LIST) : undefined,
    keywords: typeof r.keywords === 'string' ? r.keywords.trim().slice(0, 200) || undefined : undefined,
    ignoreRole: r.ignoreRole === true ? true : undefined,
    workplace: Array.isArray(r.workplace) ? pick(r.workplace, WORKPLACE_LIST) : d.workplace,
    // 'worldwide' (gone) was a narrower 'mine'; the first version had an openToMe switch.
    applicants: r.applicants === 'any' || (r.applicants === undefined && r.openToMe === false) ? 'any' : d.applicants,
    // Before Job location: regions and countries apart.
    locations: Array.isArray(r.locations)
      ? [...new Set(r.locations.filter(isLocation))]
      : [...pick(r.regions, REGION_LIST), ...codes(r.countries, /^[A-Z]{2}$/)],
    seniority: pick(r.seniority, SENIORITY_LIST),
    employmentType: pick(r.employmentType, EMPLOYMENT_LIST),
    hasPay: bool(r.hasPay, d.hasPay),
    minPay,
    postedWithinDays: oneOf(r.postedWithinDays, POSTED_WITHIN),
    visa: bool(r.visa, d.visa),
    maxExperienceYears: oneOf(r.maxExperienceYears, MAX_EXPERIENCE),
    languages: codes(r.languages, /^[a-z]{2}$/),
    hideAgencies: bool(r.hideAgencies, d.hideAgencies),
    includeMarketplaces: bool(r.includeMarketplaces, d.includeMarketplaces),
    sort: r.sort === 'posted' || r.sort === 'relevance' || r.sort === 'newest' ? r.sort : 'forYou',
  }
}

export type JobListItem = JobSummary | EarlyAccess['previews'][number]

/** One cached first page of the job list. */
export interface JobsCacheEntry {
  earlyAccess?: Omit<EarlyAccess, 'previews'>
  at: number
  items: JobListItem[]
  nextCursor: string | null
  /** A Free list's profile matches end before this job ('end': after the rows so far); Pro shows more. */
  moreMatchesAt?: string
}

/**
 * What this browser session keeps outside the account (chrome.storage.session
 * via lib/store.ts: memory only, cleared at sign-out). `user` and `plan` are
 * whose entries these are and the plan they were fetched under: another
 * account or plan sees different jobs, so a mismatch empties the cache.
 */
export interface SessionStorage {
  overlayPro: { userId: string; expiresAt: string | null } | null
  jobsCache: {
    user: string | null
    plan: string | null
    entries: Record<string, JobsCacheEntry>
    /** When a save or hide last changed the cached jobs: a fetch started before it is out of date. */
    editedAt?: number
  }
}

export const sessionDefaults = (): SessionStorage => ({ overlayPro: null, jobsCache: { user: null, plan: null, entries: {} } })
