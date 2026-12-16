// /v1/apply and the MCP: applications prepared ahead of time
// (answers, CV, cover letter) and applied in batches by the LazyHundred
// extension, in front of the person, who always presses the site's own submit.

// ---------- Forms ----------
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

/** A well-known field: filled from the profile by what it is, not by its wording. */
export type FormFieldRole =
  | 'first_name'
  | 'last_name'
  | 'full_name'
  | 'email'
  | 'phone'
  | 'location'
  | 'linkedin'
  | 'github'
  | 'website'
  | 'current_company'
  | 'resume'
  | 'cover_letter'

export type FormOption = { label: string; value: string }

/** One question on an application form, the same shape whichever ATS it came from. */
export type FormQuestion = {
  /** The ATS's field name/path (Greenhouse `question_123`, Lever `cards[…][field0]`, Ashby `_systemfield_email`), or `label:<normalized>` when captured from a page without one. */
  id: string
  label: string
  description: string | null
  type: FormQuestionType
  required: boolean
  /** select / multiselect / boolean: the exact visible choices. */
  options: FormOption[] | null
  maxLength: number | null
  role: FormFieldRole | null
  /** EEO / demographic: never pre-filled, never answered by an agent or AI. */
  demographic: boolean
}

// ---------- Prepared applications ----------
export type PreparedStatus = 'preparing' | 'ready' | 'applying' | 'submitted' | 'needs_you' | 'skipped' | 'failed'

export type AnswerSource = 'profile' | 'bank' | 'agent' | 'ai' | 'person'

/** Where the questions came from: read from the ATS ahead of time, captured on the page, or not known yet. */
export type FormSource = 'ats' | 'page' | 'none'

export type NeedsYouReason = 'gaps' | 'login_required' | 'multi_page' | 'later' | 'form_changed'
export type FailReason = 'job_closed' | 'page_not_found' | 'no_form'

/** An answer: option questions hold the exact option label(s). */
export type PreparedAnswer = {
  questionId: string
  value: string | string[]
  source: AnswerSource
  /** Set when it came from the answer bank. */
  bankAnswerId: string | null
}

/** One row of the queue, for lists. */
export type PreparedSummary = {
  id: string
  jobId: string
  title: string | null
  company: string | null
  ats: string | null
  /** The apply page the extension opens. */
  url: string
  status: PreparedStatus
  reason: NeedsYouReason | FailReason | null
  /** Required questions still without an answer (the person fills them on the page). */
  gaps: number
  queuedAt: string | null
  updatedAt: string
}

export type PlanQuestion = FormQuestion & {
  answer: PreparedAnswer | null
  /** No answer yet, not demographic, not a file: an agent may answer it. */
  needsAnswer: boolean
}

/** Everything the extension needs to fill one application. GET /v1/apply/queue/:id */
export type ApplyPlan = PreparedSummary & {
  formSource: FormSource
  questions: PlanQuestion[]
  /** The CV to attach; null = the person's default CV. */
  resume: { id: string; label: string; fileName: string | null } | null
  coverLetter: string | null
}

export type QueueRefusal = 'not_found' | 'job_closed' | 'already_applied' | 'employer_limit' | 'daily_limit'
/** One job's result from POST /v1/apply/queue. */
export type QueueResult = { jobId: string; ok: true; item: PreparedSummary } | { jobId: string; ok: false; reason: QueueRefusal }

/** POST /v1/apply/queue/:id/captured: the fields the extension found on the page. */
export type CapturedFormInput = { questions: FormQuestion[] }

/** POST /v1/apply/queue/:id/outcome. 'release' puts an unfinished item back to ready (tab closed, batch stopped). */
export type ApplyOutcomeInput =
  | {
      outcome: 'submitted'
      /** What was in the form when the person submitted (their edits win). */
      answers: { questionId: string; value: string | string[] }[]
      /** Fields on the page that weren't in the plan and the person filled. */
      extra: { question: string; value: string }[]
      resumeId?: string | null
    }
  | { outcome: 'skipped' }
  | { outcome: 'needs_you'; reason: NeedsYouReason }
  | { outcome: 'failed'; reason: FailReason }
  | { outcome: 'release' }

// ---------- Our AI while applying ----------

/** A field on the page that nothing we know filled. Options: the EXACT visible option texts. */
export type PageField = {
  id: number
  question: string
  /** 'text' | 'textarea' | 'select' | 'radio' | 'checkbox' | 'combobox' | … */
  kind: string
  options?: string[]
  required?: boolean
  maxLength?: number
}

/** A filled field to check: our AI corrects it only when the facts show it is wrong. */
export type PageFilledField = {
  id: number
  question: string
  kind: string
  options?: string[]
  maxLength?: number
  currentValue: string
}

/**
 * POST /v1/apply/page-answers: our AI answers a page's form from the
 * profile and saved answers (never demographic questions). At most 40
 * fields and 40 filled ones; the job is a directory job, or the page's own
 * address and text (at most 20,000 characters). AI_UNAVAILABLE without AI.
 */
export type PageAnswersInput = {
  fields: PageField[]
  verify: PageFilledField[]
  jobId?: string | null
  pageUrl?: string
  pageText?: string
}

export type PageAnswers = {
  /** One per field asked; value null = the facts can't answer it (it stays with the person). */
  results: { id: number; value: string | null }[]
  corrections: { id: number; value: string }[]
}

/**
 * POST /v1/cover-letters: our AI writes a letter for the person to edit
 * (nothing is saved), for one job (a directory job, or a job page's text)
 * or a general one when neither is sent; it adapts the saved letter when
 * there is one. VALIDATION_FAILED on `profile` when there is nothing to
 * write from; AI_UNAVAILABLE without AI.
 */
export type CoverLetterInput = { jobId?: string | null; jobText?: string }
export type CoverLetter = { letter: string }
