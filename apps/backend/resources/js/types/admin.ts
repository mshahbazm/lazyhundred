// What the admin pages get from the server (package admin, handlers/admin*). Dates are ISO strings.
import type { Plan } from '@/types'
import type { PlanStatus } from '@/types/applying'

/** A page of an admin list (admin.Page): Inertia's <InfiniteScroll> appends `data` as you scroll. */
export type ListPage<T> = { data: T[]; nextCursor: string | null }

export type WorkplaceType = 'REMOTE' | 'HYBRID' | 'ONSITE'
export type CompanyKind = 'direct' | 'agency' | 'staffing' | 'marketplace' | 'unknown'
export type Place = { addressLocality?: string; addressRegion?: string; addressCountry?: string }
export type Pay = { currency: string | null; unit: string | null; min: number | null; max: number | null }

// ── Overview ──

export type Counts = { overview: Overview; health: CrawlHealth }

export type AIUsage = {
  calls: number
  inputTokens: number
  cachedInputTokens: number
  outputTokens: number
  reasoningTokens: number
  costMicroUsd: number
  unknownCost: number
}

export type Overview = {
  computedAt: string
  companies: { total: number; withOpenJobs: number; new7d: number }
  boards: {
    total: number
    watched: number
    neverChecked: number
    withOpenJobs: number
    failing: number
    dueNow: number
  }
  jobs: { open: number; new24h: number; new7d: number; closed24h: number }
  users: { total: number; new7d: number; activeToday: number; paid: number; admins: number }
  ai: { day: AIUsage; month: AIUsage; all: AIUsage; byPurpose: (AIUsage & { purpose: string })[] }
  accuracy: { liveCorrect: number; low: number; high: number; coveredShare: number } | null
}

export type CrawlErrorKind = 'not_found' | 'http_4xx' | 'http_5xx' | 'timeout' | 'shape' | 'busy' | 'other'

export type AtsHealth = {
  source: string
  active: number
  moved: number
  dead: number
  withOpenJobs: number
  neverChecked: number
  openJobs: number
  dueNew: number
  dueKnown: number
  oldestDueHours: number | null
  failing: Partial<Record<CrawlErrorKind, number>>
  audit: {
    day: string
    sampled: number
    boards: number
    liveCorrect: number
    low: number
    high: number
    stale: number
    wrong: number
    missing: number
    unreachable: number
  } | null
}

export type CrawlHealth = {
  computedAt: string
  ats: AtsHealth[]
  emptied: { feedId: string; source: string; slug: string; employerId: string | null; closed: number; open: number }[]
  discovery: {
    job: string
    lastStartedAt: string | null
    minutes: number | null
    lastFound: number | null
    lastNew: number | null
    lastError: string | null
    note: string | null
    waitingFor: string | null
    failures: number
    nextRunAt: string
  }[]
  details: Record<string, number>
}

// ── Companies ──

export type CompanyRow = {
  id: string
  name: string
  website: string | null
  logoUrl: string | null
  industry: string | null
  kind: CompanyKind
  size: string | null
  country: string | null
  openJobs: number
  newJobs30d: number
  ats: string[]
  createdAt: string
}

export type Board = {
  id: string
  source: string
  slug: string
  name: string | null
  status: string
  foundVia: string
  openJobs: number
  failures: number
  lastError: string | null
  lastCheckedAt: string | null
  lastOkAt: string | null
  lastChangedAt: string | null
  nextCheckAt: string
  catchingUp: boolean
  createdAt: string
}

export type CompanyMonth = {
  month: string
  opened: number
  backlog: number
  closed: number
  openAtEnd: number
  medianDaysOpen: number | null
}

export type Company = CompanyRow & {
  description: string | null
  links: Record<string, string>
  logoSource: string | null
  industryStated: boolean
  sizeSource: 'stated' | 'estimated' | null
  employeeCount: number | null
  foundedYear: number | null
  address: {
    streetAddress?: string
    addressLocality?: string
    addressRegion?: string
    postalCode?: string
    addressCountry?: string
  } | null
  hq: { country: string | null; city: string | null }
  hiresFrom: string[] | null
  remotePercent: number | null
  duplicatePercent: number | null
  focusCategories: string[] | null
  typicalPay: Pay | null
  enrich: {
    factsAt: string | null
    homepageReadAt: string | null
    homepageError: string | null
    industryAt: string | null
    industryFailures: number
    industryError: string | null
  }
  updatedAt: string
  boards: Board[]
  jobs: JobRow[]
  months: CompanyMonth[]
}

export type CompanyFilters = {
  q: string
  hasWebsite: boolean | null
  industry: string
  country: string
  ats: string
  size: string
  sort: string
}

// ── Jobs ──

export type JobRow = {
  id: string
  title: string
  company: { id: string; name: string } | null
  source: string
  countries: string[]
  category: string | null
  workplaceType: WorkplaceType | null
  status: 'open' | 'closed'
  firstSeenAt: string
  closedAt: string | null
}

export type Job = JobRow & {
  identifier: string
  url: string
  applyUrl: string | null
  description: string
  language: string | null
  datePosted: string | null
  validThrough: string | null
  employmentType: string[] | null
  salary: Pay | null
  seniority: string | null
  visaSponsorship: string | null
  experienceYears: number | null
  educationLevel: string | null
  applicantLocations: string[] | null
  locations: Place[]
  workHours: string | null
  department: string | null
  industry: string | null
  hiringFor: string | null
  skills: string[] | null
  board: { id: string; source: string; slug: string; status: string; lastOkAt: string | null }
  fingerprint: string | null
  repostOf: string | null
  preExisting: boolean | null
  lastSeenAt: string
  missedChecks: number
  reopenedAt: string | null
  listingHash: string | null
  contentHash: string
  stated: Record<string, unknown> | null
  createdAt: string
  updatedAt: string
  saves: number
  applications: number
  prepared: number
}

/** The jobs list's own filters (the directory's are read from the address, lib/jobs.ts). */
export type JobFilters = {
  status: string
  ats: string
  company: string
}

// ── People ──

export type UserRow = {
  id: string
  email: string
  name: string
  role: 'user' | 'admin'
  plan: Plan
  interval?: PlanStatus['interval']
  planExpiresAt: string | null
  hasProfile: boolean
  savedJobs: number
  applications: number
  cvs: number
  connectedApps: number
  createdAt: string
  lastSeenAt: string | null
}

export type User = UserRow & {
  image: string | null
  locale: string | null
  signIn: string[] | null
  planStatus: PlanStatus
  subscribed: boolean
  profile: {
    headline: string | null
    country: string | null
    city: string | null
    yearsExperience: number | null
    skills: number
    categories: string[] | null
    openToWork: boolean
    updatedAt: string
  } | null
  cvList:
    | {
        id: string
        label: string
        source: string
        status: string | null
        isDefault: boolean
        sizeBytes: number | null
        createdAt: string
      }[]
    | null
  applicationList:
    | {
        id: string
        jobId: string | null
        title: string | null
        company: string | null
        status: string
        source: string
        appliedAt: string | null
        updatedAt: string
      }[]
    | null
  savedJobList:
    | {
        id: string
        jobId: string | null
        title: string | null
        company: string | null
        status: string
        createdAt: string
      }[]
    | null
  prepared: Record<string, number>
  connectedAppList:
    | {
        clientId: string
        name: string | null
        uri: string | null
        icon: string | null
        connectedAt: string
        lastUsedAt: string | null
      }[]
    | null
  ai: {
    calls30d: number
    costMicroUsd30d: number
    costMicroUsdAll: number
    recent:
      | {
          id: string
          purpose: string
          model: string
          outcome: string
          inputTokens: number
          outputTokens: number
          costMicroUsd: number | null
          createdAt: string
        }[]
      | null
  }
}

export type UserFilters = { q: string; plan: string; role: string; hasProfile: boolean | null }

// ── Data keys and the log ──

export type DataKey = {
  id: string
  name: string
  keyPrefix: string
  createdAt: string
  revokedAt: string | null
  lastUsedAt: string | null
  requests30d: number
  rows30d: number
  usage: { day: string; requests: number; rows: number }[]
}

export type LogAction = 'grant_admin' | 'revoke_admin' | 'set_plan' | 'revoke_data_key'

export type LogEntry = {
  id: string
  action: LogAction
  actor: { id: string; email: string } | null
  target: { kind: 'user' | 'data_key'; id: string; label: string }
  before: string | null
  after: string | null
  createdAt: string
}
