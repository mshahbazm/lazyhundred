// The job directory as the server sends it (directory/summary.go, savedjobs/savedjobs.go): the same
// shapes as /v1/jobs and /v1/saved-jobs (packages/shared/src/contracts/jobs.ts), written out here
// because this app doesn't import the shared package.

export type JobCategory =
  | 'sales'
  | 'marketing'
  | 'support'
  | 'finance'
  | 'admin'
  | 'design'
  | 'tech'
  | 'engineering'
  | 'other'
export type JobWorkplaceType = 'REMOTE' | 'HYBRID' | 'ONSITE'
export type JobEmploymentType =
  | 'FULL_TIME'
  | 'PART_TIME'
  | 'CONTRACTOR'
  | 'TEMPORARY'
  | 'INTERN'
  | 'PER_DIEM'
  | 'VOLUNTEER'
  | 'OTHER'
export type JobSalaryUnit = 'HOUR' | 'DAY' | 'WEEK' | 'MONTH' | 'YEAR'
export type JobSeniority = 'intern' | 'entry' | 'mid' | 'senior' | 'lead' | 'executive'
export type EmployerKindValue = 'direct' | 'agency' | 'staffing' | 'marketplace' | 'unknown'
export type LocationRegion = 'EUROPE' | 'LATAM' | 'APAC' | 'AFRICA' | 'MENA' | 'EMEA' | 'NORTH_AMERICA'
export type CompanySize = '1-10' | '11-50' | '51-200' | '201-500' | '501-1000' | '1001-5000' | '5001-10000' | '10001+'
export type CompanyLinkSite =
  | 'linkedin'
  | 'x'
  | 'facebook'
  | 'instagram'
  | 'youtube'
  | 'tiktok'
  | 'github'
  | 'glassdoor'
  | 'crunchbase'

export type JobSalary = { currency: string | null; min: number | null; max: number | null; unit: JobSalaryUnit | null }

/** schema.org Place, flattened. Country is ISO alpha-2 when known. */
export type JobPlace = { addressLocality?: string; addressRegion?: string; addressCountry?: string }

/** A job in a list: everything but the long text. */
export type JobSummary = {
  earlyAccessDays?: number
  id: string
  title: string
  employer: {
    id: string | null
    name: string
    logoUrl: string | null
    kind: EmployerKindValue
    country: string | null
    city: string | null
    industry: string | null
  }
  hiringFor: string | null
  category: JobCategory | null
  seniority: JobSeniority | null
  workplaceType: JobWorkplaceType | null
  employmentType: JobEmploymentType[]
  salary: JobSalary | null
  /** ISO country codes and region tokens (WORLDWIDE, EUROPE, …). Empty = the job doesn't say. */
  applicantLocations: string[]
  locations: JobPlace[]
  /** Spoken languages the job requires (its text's, and the one it is written in unless it says otherwise) and the ones nice to have (ISO 639-1). */
  requiredLanguages: string[]
  preferredLanguages: string[]
  datePosted: string | null
  firstSeenAt: string
  updatedAt: string
  /** Open more than 90 days. */
  longOpen: boolean
  /** A new posting of a job this company closed earlier. */
  reposted: boolean
  /** The employer's own job page; empty for a guest, who applies by signing in first. */
  url: string
  applyUrl: string | null
  saved: boolean
}

/** The company behind a job in full. */
export type CompanyProfile = {
  id: string
  name: string
  website: string | null
  logoUrl: string | null
  description: string | null
  industry: string | null
  size: { band: CompanySize; estimated: boolean } | null
  employeeCount: number | null
  foundedYear: number | null
  country: string | null
  city: string | null
  links: Partial<Record<CompanyLinkSite, string>>
  focusCategories: JobCategory[]
  hiring: {
    openJobs: number
    newLast30Days: number
    remotePercent: number | null
    pay: { currency: string; unit: JobSalaryUnit; min: number | null; max: number | null } | null
  }
}

/** One job. Closed jobs stay readable. */
export type JobDetail = JobSummary & {
  description: string
  workHours: string | null
  department: string | null
  language: string | null
  skills: string[]
  validThrough: string | null
  status: 'open' | 'closed'
  company: CompanyProfile | null
}

/** A job the person saved (here or in the extension). `jobId` is set when the job is in the directory. */
export type SavedJob = {
  id: string
  jobId: string | null
  url: string
  title: string | null
  company: string | null
  status: 'saved' | 'dismissed'
  createdAt: string
  updatedAt: string
  /** The job's page (/jobs/{id}-{slug}), when the job is in the directory. */
  path?: string
}

/** A page of a list for <InfiniteScroll>. */
export type ScrollPage<T> = { data: T[]; nextCursor: string | null }

/** A job in the board's list, with its page's address (/jobs/{id}-{slug}, handlers/jobpages). */
export type ListedJob = Pick<
  JobSummary,
  | 'id'
  | 'title'
  | 'workplaceType'
  | 'salary'
  | 'applicantLocations'
  | 'locations'
  | 'earlyAccessDays'
  | 'datePosted'
  | 'firstSeenAt'
  | 'longOpen'
  | 'reposted'
  | 'saved'
> & {
  path: string
  employer: Pick<JobSummary['employer'], 'name' | 'logoUrl' | 'kind'>
  recommended?: boolean
  matchedSkills?: string[]
}

/**
 * A page of the board's list. A guest's search is its first 60 jobs; on their last page,
 * signInForMore says more jobs match. moreMatches: a Free list of matches ends here. tooSlow: retry the page with the same filters and cursor.
 */
export type JobListPage = ScrollPage<ListedJob | LockedJob> & {
  earlyAccess: { days: number; count: number; more: boolean } | null
  signInForMore: boolean
  /** The person's profile matches shown end on this page; Pro shows every close match. */
  moreMatches: boolean
  tooSlow: boolean
}

/** The person's saved job search (profile.jobSearch): kinds of work, a role in their words, where they live. */
export type SavedSearch = { categories: string[]; role: string; country: string }

/** The person's fit for a job (fit/fit.go; JobFit in packages/shared/src/contracts/fit.ts). */
export type FitDepth = 'quick' | 'full'
export type FitRequirement = {
  requirement: string
  mustHave: boolean
  relevance: 'direct' | 'transferable' | 'unrelated'
  /** 1-5. */
  score: number
  evidence: string[]
  commentary: string
  notShown: boolean
}
type FitBase = {
  id: string
  jobId: string | null
  depth: FitDepth
  strengths: string[]
  gaps: string[]
  requirements: FitRequirement[]
  updatedAt: string
}
/** `rating` while our AI works on it (the page asks again), then `done` with the score or `failed` with why. */
export type JobFit =
  | (FitBase & { status: 'done'; /** 1-10. */ score: number; verdict: string; failure: null })
  | (FitBase & { status: 'rating' | 'failed'; score: null; verdict: null; failure: string | null })

/** Locked previews have no job identity, employer or links. */
export type LockedJob = {
  position: number
  title: string
  category: JobCategory | null
  seniority: JobSeniority | null
  workplaceType: JobWorkplaceType | null
  country: string
  applicantLocations: string[]
  salary: JobSalary | null
  skills: string[]
  ageHours: number
}
