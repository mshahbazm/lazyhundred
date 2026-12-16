// /v1/pending-questions: application questions met while filling that have no
// answer yet. They wait here until the person answers them (the answer goes to
// /v1/answers) or dismisses them.
import type { FormQuestionType } from './apply'

export type PendingQuestion = {
  id: string
  question: string
  /** Where it was met, e.g. "textarea, required, Greenhouse". */
  fieldContext: string | null
  /** The kind of field it was on the page; null when not known. */
  type: FormQuestionType | null
  /** select / multiselect / boolean: the visible choices, exactly as the page labels them; null otherwise or when not known. */
  options: string[] | null
  jobUrl: string | null
  createdAt: string
}

/** POST /v1/pending-questions. The same normalized question again returns the existing row. */
export type AddPendingQuestionInput = {
  question: string
  fieldContext?: string
  type?: FormQuestionType
  options?: string[]
  jobUrl?: string
}
