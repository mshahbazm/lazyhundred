// What the applying pages get from the server: the same shapes as the API's
// (packages/shared/src/contracts/apply.ts, applications.ts, plans.ts).
import type { Plan } from '@/types'

export type PreparedStatus = 'preparing' | 'ready' | 'applying' | 'submitted' | 'needs_you' | 'skipped' | 'failed'
export type NeedsYouReason = 'gaps' | 'login_required' | 'multi_page' | 'later' | 'form_changed'
export type FailReason = 'job_closed' | 'page_not_found' | 'no_form'
export type QueueRefusal = 'not_found' | 'job_closed' | 'already_applied' | 'employer_limit' | 'daily_limit'
export type AnswerSource = 'profile' | 'bank' | 'agent' | 'ai' | 'person'
export type FormSource = 'ats' | 'page' | 'none'
export type QuestionType =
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

export const APPLICATION_STATUSES = [
  'draft',
  'applied',
  'interviewing',
  'offer',
  'hired',
  'rejected',
  'withdrawn',
] as const
export type ApplicationStatus = (typeof APPLICATION_STATUSES)[number]
export type ApplicationSource = 'extension' | 'mcp' | 'manual' | 'auto'

/** One application in the apply queue. */
export type PreparedSummary = {
  id: string
  jobId: string
  title: string | null
  company: string | null
  ats: string | null
  url: string
  status: PreparedStatus
  reason: NeedsYouReason | FailReason | null
  gaps: number
  queuedAt: string | null
  updatedAt: string
}

export type PlanQuestion = {
  id: string
  label: string
  description: string | null
  type: QuestionType
  required: boolean
  options: { label: string; value: string }[] | null
  maxLength: number | null
  role: string | null
  demographic: boolean
  answer: { questionId: string; value: string | string[]; source: AnswerSource; bankAnswerId: string | null } | null
  needsAnswer: boolean
}

/** One prepared application, opened: what the extension will put in the form, and the CVs to pick from. */
export type PreparedDetail = PreparedSummary & {
  formSource: FormSource
  questions: PlanQuestion[]
  resume: { id: string; label: string; fileName: string | null } | null
  coverLetter: string | null
  resumes: { id: string; label: string; isDefault: boolean }[]
}

/** A sent application (the tracker). */
export type Application = {
  id: string
  jobId: string | null
  url: string
  title: string | null
  company: string | null
  ats: string | null
  status: ApplicationStatus
  source: ApplicationSource
  appliedAt: string | null
  createdAt: string
}

export type PlanLimits = {
  monthlyAutoApplies: number
  jobDelayHours: number
  dailyCvs: number
  dailyLetters: number
  dailyFits: number
  dailyPageAnswers: number
  dailyPreparations: number
  dailyPolishes: number
  dailyQueue: number
  mcp: boolean
  mcpReads: {
    searchesPerDay: number
    searchesPerMinute: number
    jobViewsPerDay: number
    jobViewsPerMinute: number
  }
}

export type PlanStatus = {
  plan: Plan
  interval?: 'weekly' | 'monthly'
  priceCents?: number
  limits: PlanLimits
  expiresAt: string | null
}
