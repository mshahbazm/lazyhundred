// The person's profile: the one document that describes them (identity, work,
// education, skills, facts, what they're looking for). The API (apps/backend)
// stores it as-is (GET/PUT /v1/profile `data`); the extension and the website
// read it through these types. Pure types and functions only, so it can be
// imported anywhere (subpath "@lazyhundred/shared/profile").
//
// Stored data is versioned and migrated on READ (normalizeProfile): extend the
// normalizer, never write a destructive migration.

// ---------- Profile (v2 — schema adopted from the cuee ATS candidate model) ----------
// Dates are split integers (month 1-12, year), never strings/Date objects.
// Durations are COMPUTED in code (deterministic), not trusted from an LLM.

export interface ProfileLinks {
  website?: string
  github?: string
  linkedin?: string
  portfolio?: string
  other?: string
}

export type ContractType =
  | 'full_time'
  | 'part_time'
  | 'contract'
  | 'freelance'
  | 'internship'
  | 'temporary'

export interface WorkEntry {
  id: string
  company: string
  companyUrl?: string
  title: string
  location?: string
  contractType?: ContractType
  startMonth?: number // 1-12
  startYear?: number
  endMonth?: number
  endYear?: number
  isCurrent: boolean
  skills: string[] // tech used in THIS role (cuee: per-experience skills)
  highlights: string[]
}

export interface EducationEntry {
  id: string
  school: string
  degree: string
  fieldOfStudy?: string
  gpa?: string
  description?: string // honors, thesis, activities
  startYear?: number
  endYear?: number
  isCurrent?: boolean
}

export type SkillProficiency = 'basic' | 'intermediate' | 'advanced' | 'expert'

export interface SkillEntry {
  name: string
  proficiency?: SkillProficiency
  category?: 'primary' | 'secondary'
}

export type LanguageProficiency =
  | 'elementary'
  | 'limited_working'
  | 'professional_working'
  | 'full_professional'
  | 'native_bilingual'

export type CefrLevel = 'A1' | 'A2' | 'B1' | 'B2' | 'C1' | 'C2'
export interface CefrSkills {
  listening: CefrLevel
  reading: CefrLevel
  spokenInteraction: CefrLevel
  spokenProduction: CefrLevel
  writing: CefrLevel
}
export interface LanguageEntry {
  langCode: string // 2-letter ISO
  name: string
  proficiency: LanguageProficiency
  /** Optional per-skill CEFR self-assessment (Europass grid). When absent, the
   *  single `proficiency` is mapped and repeated across all five skills. */
  cefr?: CefrSkills
}

export interface CertificationEntry {
  name: string
  issuingOrganization?: string
  year?: number
}

export interface ProfileFacts {
  salaryHourly?: number // desired hourly rate — a plain number (currency-agnostic)
  salaryCurrency?: string // ISO 4217 code of both rates, e.g. "USD"
  salaryMonthly?: number // desired monthly rate — a plain number
  jobType?: string // stable keys they're after, comma-joined, e.g. "full_time, contract"
  noticeDays?: number // days until they can start; 0 = immediately
  timezone?: string
  englishLevel?: string
  needsSponsorship?: string // plain answer, e.g. "No"
  authorizedCountries?: string // e.g. "Pakistan; remote worldwide"
  relocation?: string
  hoursOverlap?: string
  yearsOfExperience?: string
}

export interface Profile {
  identity: {
    firstName: string
    lastName: string
    email: string
    phone: string
    location: string // "Lahore, Pakistan"
    city?: string
    country?: string // 2-letter ISO where known
    pronouns?: string
    // Regional-format fields — only used by photo/personal-data CV formats
    // (Europass, Continental). Optional; Anglo/ATS formats ignore them.
    photo?: string // a data: URL (JPEG/PNG) — embedded top-right on photo formats
    dateOfBirth?: string // free text or ISO 'YYYY-MM-DD'
    nationality?: string
    sex?: string // e.g. "Male"/"Female" — shown on Europass; optional everywhere
    drivingLicence?: string // e.g. "B" — Europass personal skills
  }
  headline: string // "AI Agent Engineer"
  summary: string
  // Exactly-3 recruiter-scannable bullets (expertise / seniority signal /
  // top measurable achievement), each under ~12 words. cuee's `highlights`.
  highlights: string[]
  industries: string[] // inferred verticals: FinTech, SaaS…
  // Bias-light, keyword-rich one-liner built for search/matching (feed, v3).
  aboutCandidate?: string
  /** Editable writing reference, never a universal application answer. */
  coverLetter?: string
  skills: SkillEntry[]
  work: WorkEntry[]
  education: EducationEntry[]
  languages: LanguageEntry[]
  certifications: CertificationEntry[]
  links: ProfileLinks
  facts: ProfileFacts
  /** Optional Europass "Personal skills" extras + additional information. Used
   *  only by the Europass format; every other format ignores them. */
  europass?: {
    communicationSkills?: string[]
    organisationalSkills?: string[]
    digitalSkills?: {
      informationProcessing?: string
      communication?: string
      contentCreation?: string
      safety?: string
      problemSolving?: string
      note?: string
    }
    additionalInformation?: { label: string; value: string }[]
  }
  /**
   * The raw material this profile was DERIVED from, kept verbatim so we can
   * re-process it with a better prompt, ground the profile-site agent in the
   * user's own words, and trace a structured line back to what they actually
   * said. Keyed by a meaningful name (what + why): `noCvIntro` (the "I don't
   * have a CV" free-form box), `followups` (answers to the AI's questions),
   * `pastedCv`, `note`. Rides in the profile jsonb — no table, syncs as-is.
   */
  sources?: Record<string, { text: string; at: number }>
  /**
   * What they're looking for, from the first screen: kinds of work (job
   * categories, or a typed role for "something else") and the country they live
   * in, which decides the jobs they can apply to. Drives the Jobs list.
   */
  jobSearch?: JobSearch
  /**
   * Onboarding / guided-help progress. Rides in the profile jsonb so it syncs
   * (server is the source of truth). Each guided flow nests its own state under
   * a named key; `resume` is help with a first profile (the extension's profile
   * wizard: upload a CV, or the basics by hand). `wanted` means we should help
   * this account start a profile; it is cleared once the wizard finishes. It is
   * set explicitly, NOT derived from content: an unset flag (false — the
   * default, and every legacy/has-CV account) means "no help needed," so the
   * Profile view is shown rather than the wizard.
   */
  onboarding?: {
    resume?: { wanted?: boolean }
    /**
     * Which half of the product this account is here for, picked on the first
     * screen after sign-in on the web. `hired` = job hunting. `found` = a
     * professional who wants a page to send people to, not a résumé. The
     * extension does not read this today — it is declared here so a sync
     * round-trip never drops it. Unset = treat as `hired`.
     */
    intent?: ProfileIntent
    /** What they do, as a stable key (`doctor`, `lawyer`, …) or free text when
     *  they picked "something else". Set by the web builder; carried, not read,
     *  on this side. */
    profession?: string
  }
}

/** See `Profile.onboarding.intent`. */
export type ProfileIntent = 'hired' | 'found'

export const emptyProfile = (): Profile => ({
  identity: { firstName: '', lastName: '', email: '', phone: '', location: '' },
  headline: '',
  summary: '',
  highlights: [],
  industries: [],
  skills: [],
  work: [],
  education: [],
  languages: [],
  certifications: [],
  links: {},
  facts: {},
})

// ---------- date/duration helpers ----------

export function parseYm(s: string): { year?: number; month?: number } {
  const m = s.trim().match(/^(\d{4})(?:[-/.](\d{1,2}))?$/)
  if (!m) return {}
  const year = Number(m[1])
  const month = m[2] ? Math.min(12, Math.max(1, Number(m[2]))) : undefined
  return { year, month }
}

export function ymString(year?: number, month?: number): string {
  if (!year) return ''
  return month ? `${year}-${String(month).padStart(2, '0')}` : String(year)
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

export function ymLabel(year?: number, month?: number): string {
  if (!year) return ''
  return month ? `${MONTHS[month - 1]} ${year}` : String(year)
}

export function workPeriodLabel(w: WorkEntry): string {
  const start = ymLabel(w.startYear, w.startMonth)
  const end = w.isCurrent || (!w.endYear && start) ? 'Present' : ymLabel(w.endYear, w.endMonth)
  return [start, end].filter(Boolean).join(' — ')
}

export function durationInMonths(w: WorkEntry, now = new Date()): number | null {
  if (!w.startYear) return null
  const startM = (w.startMonth ?? 1) - 1
  const endY = w.isCurrent || !w.endYear ? now.getFullYear() : w.endYear
  const endM = w.isCurrent || !w.endYear ? now.getMonth() : (w.endMonth ?? 12) - 1
  return Math.max(0, (endY - w.startYear) * 12 + (endM - startM))
}

export function totalExperienceYears(profile: Profile): number | null {
  const months = profile.work.map((w) => durationInMonths(w)).filter((m): m is number => m !== null)
  if (!months.length) return null
  return Math.round((months.reduce((a, b) => a + b, 0) / 12) * 10) / 10
}

export const skillNames = (p: Profile) => p.skills.map((s) => s.name)

/** Whether a profile holds any real content. NOT the signal for the Home CTA —
 *  see resumeHelpDone. */
export function hasProfileContent(p: Profile): boolean {
  return Boolean(p.identity.firstName || p.headline || p.work.length || p.skills.length)
}

/** The least a profile needs before we can build a CV from it: a name, and either one experience or a few skills. */
export const CV_MIN_SKILLS = 3
export function cvMissing(p: Profile): { name: boolean; substance: boolean } {
  return {
    name: !p.identity.firstName.trim(),
    substance: !p.work.length && p.skills.length < CV_MIN_SKILLS,
  }
}
export function cvReady(p: Profile): boolean {
  const m = cvMissing(p)
  return !m.name && !m.substance
}

/** The least a profile needs before we fill an application from it: a full
 *  name, an email, and something about the person: one job, one school or a
 *  few skills (people starting out may have no work history yet). */
export type FillGap = 'name' | 'email' | 'background'
export function fillMissing(p: Profile): FillGap[] {
  const gaps: FillGap[] = []
  if (!p.identity.firstName.trim() || !p.identity.lastName.trim()) gaps.push('name')
  if (!p.identity.email.trim()) gaps.push('email')
  if (!p.work.length && !p.education.length && p.skills.length < CV_MIN_SKILLS) gaps.push('background')
  return gaps
}

/** Should we offer this account the profile wizard? A durable flag (see
 *  Profile.onboarding), cleared once the wizard finishes. Drives the extension's
 *  Profile-tab redirect. Default false → the profile is shown as-is. */
export function resumeHelpWanted(p: Profile): boolean {
  return Boolean(p.onboarding?.resume?.wanted)
}

/** Mark that this account wants the profile wizard — preserves everything else. */
export function markResumeWanted(p: Profile): Profile {
  return { ...p, onboarding: { ...p.onboarding, resume: { ...p.onboarding?.resume, wanted: true } } }
}

/** Clear the profile-wizard flag (help delivered) — preserves everything else. */
export function clearResumeWanted(p: Profile): Profile {
  return { ...p, onboarding: { ...p.onboarding, resume: { ...p.onboarding?.resume, wanted: false } } }
}


// ---------- v1 -> v2 migration (applied on load; see store.ts) ----------

export function normalizeProfile(raw: unknown): Profile {
  const empty = emptyProfile()
  if (!raw || typeof raw !== 'object') return empty
  const p = raw as Record<string, any>
  const out: Profile = {
    ...empty,
    ...p,
    identity: { ...empty.identity, ...(p.identity ?? {}) },
    links: { ...(p.links ?? {}) },
    facts: { ...(p.facts ?? {}) },
    highlights: Array.isArray(p.highlights) ? p.highlights : [],
    coverLetter: typeof p.coverLetter === 'string' ? p.coverLetter : undefined,
    jobSearch: normalizeJobSearch(p.jobSearch),
    industries: Array.isArray(p.industries) ? p.industries : [],
    // Filipino is Tagalog's ISO 639-1 code, tl; older profiles saved the three-letter fil.
    languages: (Array.isArray(p.languages) ? p.languages : []).map((l: LanguageEntry) =>
      l?.langCode === 'fil' ? { ...l, langCode: 'tl' } : l,
    ),
    certifications: Array.isArray(p.certifications) ? p.certifications : [],
  }
  // skills: v1 was string[]
  out.skills = (Array.isArray(p.skills) ? p.skills : []).map((s: any) =>
    typeof s === 'string' ? { name: s } : { name: s.name ?? '', proficiency: s.proficiency, category: s.category },
  ).filter((s: SkillEntry) => s.name)
  // work: v1 had from/to strings
  out.work = (Array.isArray(p.work) ? p.work : []).map((w: any): WorkEntry => {
    if (w.from !== undefined || w.to !== undefined) {
      const start = parseYm(String(w.from ?? ''))
      const end = parseYm(String(w.to ?? ''))
      return {
        id: w.id ?? uid(),
        company: w.company ?? '',
        title: w.title ?? '',
        location: w.location,
        startYear: start.year,
        startMonth: start.month,
        endYear: end.year,
        endMonth: end.month,
        isCurrent: !String(w.to ?? '').trim(),
        skills: [],
        highlights: Array.isArray(w.highlights) ? w.highlights : [],
      }
    }
    return {
      isCurrent: false,
      skills: [],
      highlights: [],
      ...w,
      id: w.id ?? uid(),
    }
  })
  // education: v1 had from/to strings
  out.education = (Array.isArray(p.education) ? p.education : []).map((e: any): EducationEntry => {
    if (e.from !== undefined || e.to !== undefined) {
      return {
        id: e.id ?? uid(),
        school: e.school ?? '',
        degree: e.degree ?? '',
        startYear: parseYm(String(e.from ?? '')).year,
        endYear: parseYm(String(e.to ?? '')).year,
      }
    }
    return { ...e, id: e.id ?? uid() }
  })
  return out
}


// Output of the tailor-cv workflow. Every work entry points back to the
// master profile by sourceId — the generator refuses anything it can't trace.
export interface TailoredResume {
  label: string
  headline: string
  summary: string
  highlights: string[]
  skills: string[]
  work: {
    sourceId: string // must exist in profile.work
    bullets: string[]
  }[]
  educationIds: string[]
}


/** Kinds of work a person picks on the first screen (the API's job categories, minus design/other). */
export const WORK_KINDS = ['sales', 'marketing', 'support', 'finance', 'admin', 'tech', 'engineering'] as const
export type WorkKind = (typeof WORK_KINDS)[number]

export interface JobSearch {
  categories: WorkKind[]
  /** "Something else": a role in their own words, searched as keywords. */
  role?: string
  /** ISO 3166-1 alpha-2. */
  country?: string
}

export function normalizeJobSearch(raw: unknown): JobSearch | undefined {
  if (!raw || typeof raw !== 'object') return undefined
  const r = raw as Record<string, unknown>
  const categories = Array.isArray(r.categories)
    ? (r.categories.filter((c) => (WORK_KINDS as readonly unknown[]).includes(c)) as WorkKind[])
    : []
  const role = typeof r.role === 'string' && r.role.trim() ? r.role.trim() : undefined
  const country = typeof r.country === 'string' && /^[A-Z]{2}$/.test(r.country) ? r.country : undefined
  return { categories, role, country }
}


export const uid = () => Math.random().toString(36).slice(2, 10) + Date.now().toString(36)
