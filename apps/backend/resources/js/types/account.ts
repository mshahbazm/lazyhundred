// What the server sends the profile, CV and answer pages: the same shapes as the /v1 API
// (packages/shared/src/contracts: profile, resumes, answers, pending-questions).

/** The saved profile document and the version it was saved at. */
export type SavedProfile = {
  data: Record<string, unknown>
  /** Sent back unchanged with the next save; a save based on an older version is refused. */
  version: number
  updatedAt: string
}

/** Our reading of an uploaded CV into the profile. */
export type ReadingStatus = 'pending' | 'learning' | 'done' | 'failed'
/** An uploaded CV's reading, or a tailored CV's writing (writing, then null, or failed). */
export type ResumeStatus = ReadingStatus | 'writing'

/** What reading a CV put into the profile: names of what was new, and counts (resumes.Added). */
export type ReadingAdded = {
  headline: boolean
  summary: boolean
  industries: string[] | null
  skills: string[] | null
  jobs: string[] | null
  bullets: number
  details: number
  education: string[] | null
  languages: string[] | null
  certifications: string[] | null
  links: string[] | null
}

/** A CV in a list, without its text. */
export type Resume = {
  id: string
  label: string
  source: 'uploaded' | 'generated'
  fileName: string | null
  sizeBytes: number | null
  hasFile: boolean
  jobId: string | null
  templateId: string | null
  /** The uploaded CV this one was built from: editing that upload opens this CV. */
  rebuiltFrom: string | null
  tags: string[]
  isDefault: boolean
  status: ResumeStatus | null
  /** What its reading added to the profile, once read; `addedSeen` once the person has looked. */
  added: ReadingAdded | null
  addedSeen: boolean
  createdAt: string
  updatedAt: string
}

/** An uploaded CV (resumes.Latest, the profile wizard's): its status is our reading's. */
export type UploadedResume = Resume & { source: 'uploaded'; status: ReadingStatus | null }

/** The largest CV file the server accepts. */
export const RESUME_MAX_BYTES = 10 * 1024 * 1024

export type AnswerType = 'text' | 'select' | 'boolean' | 'number'

export type Answer = {
  id: string
  question: string
  questionNorm: string
  phrasings: string[]
  /** Exactly what they wrote: the truth. */
  answer: string
  /** A cleaner phrasing of `answer` (same facts); filling prefers it. */
  polished: string | null
  answerType: AnswerType
  timesUsed: number
  lastUsedAt: string | null
  jobUrls: string[]
  /** Set when this answer is for one job page only; null = any job. */
  forJobUrl: string | null
  createdAt: string
  updatedAt: string
}

export type FormQuestionType =
  | 'text'
  | 'textarea'
  | 'email'
  | 'phone'
  | 'url'
  | 'number'
  | 'date'
  | 'select'
  | 'multiselect'
  | 'boolean'
  | 'file'
  | 'location'

/** A question met while filling that has no answer yet. */
export type PendingQuestion = {
  id: string
  question: string
  fieldContext: string | null
  type: FormQuestionType | null
  options: string[] | null
  jobUrl: string | null
  createdAt: string
}
