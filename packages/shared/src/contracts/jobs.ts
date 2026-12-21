// /v1/jobs: the job directory. Signed-in people only; there is no public job endpoint.
import type { CompanyProfile, Industry } from './companies'

// The values the crawler writes (apps/backend/crawl).
export type JobCategory = 'sales' | 'marketing' | 'support' | 'finance' | 'admin' | 'design' | 'tech' | 'engineering' | 'other'
export type JobWorkplaceType = 'REMOTE' | 'HYBRID' | 'ONSITE'
export type JobEmploymentType = 'FULL_TIME' | 'PART_TIME' | 'CONTRACTOR' | 'TEMPORARY' | 'INTERN' | 'PER_DIEM' | 'VOLUNTEER' | 'OTHER'
export type JobSalaryUnit = 'HOUR' | 'DAY' | 'WEEK' | 'MONTH' | 'YEAR'
export type JobSeniority = 'intern' | 'entry' | 'mid' | 'senior' | 'lead' | 'executive'
export type EmployerKindValue = 'direct' | 'agency' | 'staffing' | 'marketplace' | 'unknown'
export type JobReportReasonValue = 'scam' | 'filled' | 'broken_link' | 'wrong_info' | 'other'

export type JobVisaSponsorship = 'yes' | 'no'
/** Lowest to highest: a job asking for `bachelor` accepts a master's too. */
export type JobEducationLevel = 'high_school' | 'bachelor' | 'master' | 'doctorate'
/** One choice of the `location` filter: remote jobs, a region, or a country (ISO alpha-2). */
export type JobLocation = 'REMOTE' | LocationRegion | (string & {})

/** Regions for the `region` filter (WORLDWIDE is not one: that is the `worldwide` filter). */
export type LocationRegion = 'EUROPE' | 'LATAM' | 'APAC' | 'AFRICA' | 'MENA' | 'EMEA' | 'NORTH_AMERICA'
/** The ATSs we crawl. */
export type AtsSource =
  | 'workable'
  | 'manatal'
  | 'lever'
  | 'greenhouse'
  | 'ashby'
  | 'breezy'
  | 'recruitee'
  | 'teamtailor'
  | 'smartrecruiters'
  | 'personio'
  | 'bamboohr'
  | 'jazzhr'
  | 'zohorecruit'
  | 'workday'
  | 'pinpoint'
  | 'gem'
  | 'icims'
  | 'join'
  | 'oracle'
  | 'rippling'
  | 'paylocity'
  | 'ukg'
  | 'jobvite'
/**
 * newest = first found by us (default without `q`); posted = the employer's posting date (our first
 * sighting when it has none); forYou = closest profile matches first, then the reader's saved search
 * (their kinds of work open to their country, those kinds anywhere, the rest). A profile with
 * no country takes the list query's `homeCountry` (the app's guess). relevance = the jobs that best
 * fit `q`, by meaning as well as by its words, best first, at most 300 (default with `q`; needs `q`).
 */
export type JobSort = 'newest' | 'posted' | 'forYou' | 'relevance'

/**
 * The job filters, shared by GET /v1/jobs and /v1/jobs/newer.
 * Every one is optional and they combine (AND); values inside one filter are OR.
 * In the query string a list is repeated (`?country=PK&country=IN`) or
 * comma-separated (`?country=PK,IN`); booleans are true/false (or 1/0); country
 * and currency codes are taken in any case. minPay and payUnit go together.
 */
export type JobFilters = {
  /** Job function: any of these. */
  category?: JobCategory[]
  /** REMOTE, HYBRID or ONSITE: any of these. */
  workplaceType?: JobWorkplaceType[]
  /** Seniority level: any of these. */
  seniority?: JobSeniority[]
  /** Jobs offering any of these employment types. */
  employmentType?: JobEmploymentType[]
  /** The country the person lives in (ISO 3166-1 alpha-2). Keeps jobs open to applicants from that country, from a region that includes it, or worldwide. Jobs that don't say who may apply are left out. */
  from?: string
  /** true: only jobs open to applicants anywhere. */
  worldwide?: boolean
  /** Jobs located in any of these countries (ISO alpha-2): where the work is, not who may apply. */
  country?: string[]
  /** Jobs located in a country of any of these regions. */
  region?: LocationRegion[]
  /** Jobs located in this town or city (exact name, any case). */
  city?: string
  /**
   * Where the job is, any of: REMOTE (remote jobs, wherever they are listed), a region or a country
   * (ISO alpha-2). With `from`, remote jobs must still be open to that country, while on-site and
   * hybrid jobs in the places named count whoever may apply (the person would move there).
   */
  location?: JobLocation[]
  /** With payUnit: jobs whose top of range (or only figure) reaches this amount, in that unit, compared as written, never converted: send payCurrency with it, or amounts in every currency are compared. */
  minPay?: number
  /** The unit minPay is in. Send minPay and payUnit together. */
  payUnit?: JobSalaryUnit
  /** true: only jobs that state pay; false: only jobs that don't. */
  hasPay?: boolean
  /** Jobs paying in any of these currencies (ISO 4217). */
  payCurrency?: string[]
  /**
   * Full-text search on title and description. Supports "quoted phrases", OR, and -minus. Sorted by
   * relevance (the default with q), the list also takes in jobs that match its meaning in other words.
   */
  q?: string
  /** Words that must all appear in the title. */
  title?: string
  /** Postings written in any of these languages (ISO 639-1). */
  language?: string[]
  /** The spoken languages the reader speaks (ISO 639-1): jobs whose required spoken languages are all among them. */
  speaks?: string[]
  /** Jobs asking for any of these skills ("Python", "Salesforce", "Forklift"), read from the job's requirements and duties; common spellings ("golang", "react.js") count as the same skill. */
  skill?: string[]
  /** Jobs posted within this many days. */
  postedWithinDays?: number
  /** Who posts the job: direct (the employer itself), agency, staffing, marketplace (an AI-training talent marketplace such as Mercor: gig work training AI models, not a job with that company). ["direct", "unknown"] hides agencies, staffing firms and marketplaces. Without it, marketplace jobs are left out unless includeMarketplaces is true or employer names employers; given, it is used as given. */
  employerKind?: EmployerKindValue[]
  /** true: include jobs from AI-training talent marketplaces (employer kind marketplace), which are left out by default. Ignored when employerKind or employer is given. */
  includeMarketplaces?: boolean
  /** Only these employers (ids from a job's employer.id), AI-training marketplaces included. */
  employer?: string[]
  /** Never these employers (ids from a job's employer.id). */
  excludeEmployer?: string[]
  /** Employers based in any of these countries (ISO alpha-2). */
  employerCountry?: string[]
  /** What the posting says about sponsoring a work visa. Jobs that don't say are left out. */
  visaSponsorship?: JobVisaSponsorship
  /** Jobs asking for at most this many years of experience. Jobs that don't say are included. */
  maxExperienceYears?: number
  /** The person's highest schooling: jobs requiring at most this level. Jobs that don't say are included. */
  education?: JobEducationLevel
  /** Jobs from any of these applicant tracking systems. */
  source?: AtsSource[]
  /** true: one job per set of copies (same employer, title and country), the newest. */
  hideDuplicates?: boolean
}

/** GET /v1/jobs query: the filters, plus order and paging. A cursor only works with the sort that made it. */
export type ListJobsQuery = JobFilters & {
  /** newest: first found by us; posted: the employer's posting date; forYou: profile matches first, then saved-search order; relevance: the best fit for q, by meaning too (at most 300). Defaults to relevance with q, else newest. */
  sort: JobSort
  /** For forYou, when the person's profile doesn't say where they live: the country to take them to be in (the app's guess from their time zone). The profile's country wins. */
  homeCountry?: string
  /** For forYou: the order of the profile matches that lead the list. fit (the default) is best fit first; newest is the same matches newest first. */
  matchOrder?: 'fit' | 'newest'
  /** For forYou: true ends the list after the profile matches (none of the other jobs follow). Without matches (no profile yet) the list is as usual. */
  matchesOnly?: boolean
  /** nextCursor from the previous page. */
  cursor?: string
  /** 1 to 100; defaults to 25. */
  limit: number
}

/**
 * GET /v1/jobs/newer. Free accounts see jobs after the plan delay: `count`
 * is how many open jobs matching the filters they can't see yet (always 0 on a
 * plan with fresh jobs); `since` is the cutoff (ISO time): jobs posted after it are hidden.
 */
export type NewerJobs = { count: number; since: string }

export type JobSalary = { currency: string | null; min: number | null; max: number | null; unit: JobSalaryUnit | null }

/** schema.org Place, flattened. Country is ISO alpha-2 when known. */
export type JobPlace = { addressLocality?: string; addressRegion?: string; addressCountry?: string }

/** A job in a list: everything but the long text. */
export type JobSummary = {
  earlyAccessDays?: number
  id: string
  title: string
  /**
   * `id`: for the `employer` / `excludeEmployer` filters (null when we haven't matched the company yet).
   * `country` (ISO alpha-2) and `city`: where the company is based, as far as we can tell; null when unknown.
   */
  employer: {
    id: string | null
    name: string
    logoUrl: string | null
    kind: EmployerKindValue
    country: string | null
    city: string | null
    /** What the company does (INDUSTRIES); null until we know, or when none fits ('other' is never sent). */
    industry: Industry | null
  }
  /** The client's name, when an agency says who it is hiring for. */
  hiringFor: string | null
  category: JobCategory | null
  seniority: JobSeniority | null
  workplaceType: JobWorkplaceType | null
  employmentType: JobEmploymentType[]
  /** Null when the job names no pay. */
  salary: JobSalary | null
  /** ISO country codes and region tokens (WORLDWIDE, EUROPE, …). Empty = the job doesn't say. */
  applicantLocations: string[]
  locations: JobPlace[]
  /** The spoken languages the job requires (ISO 639-1): those its text requires ("fluent German", "German C1 required") and the one it is written in, unless the text says otherwise ("German is a plus", "the working language is English"). Empty = we can't tell. */
  requiredLanguages: string[]
  /** The spoken languages nice to have ("German is a plus"). Never one of requiredLanguages. */
  preferredLanguages: string[]
  datePosted: string | null
  firstSeenAt: string
  /** When what the posting says last changed (title, text, links, dates, the pay, workplace and places its ATS states); not when we last saw it. */
  updatedAt: string
  /**
   * Open more than 90 days (evergreen), counted from the earlier of its posting date and our first
   * sighting, to its closing for a closed job. A job already on its board when we found it and
   * with no posting date counts from our first sighting, so it turns true late, never early.
   */
  longOpen: boolean
  /** A new posting of a job this company closed earlier (same title and country). */
  reposted: boolean
  url: string
  applyUrl: string | null
  /** The reader saved this job (`/v1/saved-jobs`). Jobs they dismissed never appear in the list. */
  saved: boolean
}

/** GET /v1/jobs/:id. Closed jobs stay readable here (status 'closed'). */
export type JobDetail = JobSummary & {
  description: string
  workHours: string | null
  department: string | null
  language: string | null
  skills: string[]
  validThrough: string | null
  status: 'open' | 'closed'
  /** The company in full (what it does, size, links, how it hires); null when we haven't matched the company yet. */
  company: CompanyProfile | null
}

/** POST /v1/jobs/:id/report. Reporting again replaces your earlier report. */
export type ReportJobInput = {
  reason: JobReportReasonValue
  note?: string
}

/** Locked previews have no job identity, employer or links.
 * Count is a lower bound when more is true. */
export type EarlyAccess = {
  days: number
  count: number
  more: boolean
  previews: {
    /** Zero-based position in the combined page of open and locked results. */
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
  }[]
}
