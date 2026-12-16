// /v1/answers: the answer bank. Every application question the person has
// answered, matched by its normalized wording. Mirrors the extension's
// `BankAnswer` (packages/extension/src/lib/types.ts) so a sync maps one to one.

export type AnswerType = 'text' | 'select' | 'boolean' | 'number'

export type Answer = {
  id: string
  /** The latest wording it was saved under. */
  question: string
  /** Lower-cased, whitespace-collapsed, no trailing punctuation or "*": what matching compares. */
  questionNorm: string
  /** Every wording seen, oldest first. */
  phrasings: string[]
  /** Exactly what they wrote: the truth. */
  answer: string
  /** A cleaner phrasing of `answer` (same facts), written by our AI after a save (or by the person); filling prefers it. Dropped when the answer changes. */
  polished: string | null
  answerType: AnswerType
  timesUsed: number
  lastUsedAt: string | null
  /** Job pages it was used on. */
  jobUrls: string[]
  /** Set when this answer is for one job only (e.g. "why this company?"); null = any job. */
  forJobUrl: string | null
  createdAt: string
  updatedAt: string
}

/**
 * PUT /v1/answers: saves by question. Same normalized question (and same
 * `forJobUrl`) = same row; a new wording is added to `phrasings`.
 */
export type SaveAnswerInput = {
  /** The question as the form words it. */
  question: string
  /** The answer, in the person's own words. */
  answer: string
  /** A cleaner phrasing of the answer, with the same facts. */
  polished?: string | null
  /** text (default), select, boolean or number. */
  answerType?: AnswerType
  /** The job page this answer is for only (e.g. "Why this company?"); omit for an answer that fits any job. */
  forJobUrl?: string
}

/** PATCH /v1/answers/:id */
export type UpdateAnswerInput = {
  answer?: string
  polished?: string | null
  answerType?: AnswerType
}

/** POST /v1/answers/:id/used: the answer was filled into a form (on `jobUrl`, if known). */
export type AnswerUsedInput = {
  jobUrl?: string
}
