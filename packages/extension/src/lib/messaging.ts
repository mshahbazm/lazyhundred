import { type FailureInfo, AnswerType, ApplicationRecord, BankAnswer, PendingQuestion, Profile, ResumeVariant, Settings } from './types'
import type { ApplyOutcomeInput, ApplyPlan, FormQuestion, PageAnswersInput, RatedFit } from '@lazyhundred/shared'

// Content script <-> background messages.

export interface FillState {
  pro: boolean
  profile: Profile
  answerBank: BankAnswer[]
  resumes: Pick<ResumeVariant, 'id' | 'label' | 'fileName' | 'isDefault' | 'tags'>[]
  settings: Settings
}

/** What Home needs in order to pick which context state to show.
 *
 *  Note the difference between `hasFields` and `isJobPage`. Fields are weak
 *  evidence — a search box is a field, and most pages have one. Only
 *  `isJobPage` or `knownAts` justify telling the user we found an
 *  application; anything weaker has to be phrased as a question. */
export interface PageContext {
  /** This frame holds SOMETHING fillable. Not evidence of an application. */
  hasFields: boolean
  /** The on-page bubble is already mounted — Home must not repeat its offer. */
  bubbleOpen: boolean
  /** The detector scored this page as an application form, confidently. */
  isJobPage: boolean
  /** The URL matched an ATS we ship an adapter for — the strongest signal. */
  knownAts: boolean
  /** The page's own URL: "Save job" saves it by this. */
  url: string
  title: string
  company: string
  ats: string
  fieldCount: number
}

export type Msg =
  | { type: 'syncSession' }
  | { type: 'signIn'; provider: 'google' | 'linkedin' }
  | { type: 'signOut' }
  | { type: 'getFillState' }
  | { type: 'getResumeData'; resumeId: string }
  | { type: 'saveResume'; base64: string; fileName: string }
  | { type: 'tailorAttach'; jobText: string; templateId: string; note?: string }
  | {
      type: 'saveAnswer'
      questionRaw: string
      answer: string
      answerType: AnswerType
      jobUrl: string
    }
  | { type: 'markAnswerUsed'; answerId: string; jobUrl: string }
  | { type: 'capturePending'; questions: Omit<PendingQuestion, 'id' | 'capturedAt'>[] }
  | { type: 'resolvePending'; questionRaw: string; jobUrl: string }
  | { type: 'recordApplication'; record: Omit<ApplicationRecord, 'id' | 'appliedAt' | 'status'> }
  | { type: 'openSidePanel' }
  | { type: 'openProfile' }
  | { type: 'fillCurrentTab' }
  // Side panel -> background: what is the user looking at right now?
  | { type: 'pageContext' }
  // Content script -> background: how well the job on this page fits (POST /v1/page-fit).
  | { type: 'scoreFitPage'; jobText: string; jobUrl: string }
  // Content script -> background: our AI's answers for the page's form (→ PageAnswers | { error }).
  | { type: 'answerPage'; input: PageAnswersInput }
  // Background -> content script: mount the overlay and fill, whatever the
  // detector thought of this page. Sent after "Fill current tab".
  | { type: 'triggerFill' }
  // Background -> content script: describe the page without touching it.
  | { type: 'getPageContext' }
  // Firefox keeps storage.session private to extension pages.
  | { type: 'profileLanguages' }
  | { type: 'overlayAccess' }
  | { type: 'overlayAccessChanged' }
  // ---- Batch apply (Apply tab; background/batch.ts) ----
  // Side panel -> background: run, pause, resume, stop.
  | { type: 'batchStart'; ids: string[]; windowId: number }
  | { type: 'batchPause' }
  | { type: 'batchResume' }
  | { type: 'batchStop' }
  // Content script -> background: is this tab part of the run? (→ ApplyContext | null)
  | { type: 'applyContext' }
  // Content script -> background: the person pressed the site's own submit;
  // what the form held at that moment (the page may navigate away next).
  | { type: 'applySubmitClicked'; itemId: string; snapshot: SubmitSnapshot }
  // Content script -> background: that submit didn't send (the site refused it,
  // it was a step to the next page, or nothing happened): disarm.
  /** Nothing was sent after all. `answeredNo`: the person said so, and the submit snapshot goes too. */
  | { type: 'applySubmitRejected'; itemId: string; answeredNo?: boolean }
  // Content script -> background: this job's page has no form.
  | { type: 'applyNoForm'; itemId: string }
  // Side panel / content script -> background: submit was pressed and nothing settled it; did it go through?
  | { type: 'batchConfirmSent'; itemId: string; sent: boolean }
  // Content script -> background: questions read off the page when the form
  // could not be read ahead of time (→ ApplyPlan with what we could prefill).
  | { type: 'applyCaptured'; itemId: string; questions: FormQuestion[] }
  // Content script -> background: how this job ended. Anything but
  // 'submitted' moves on to the next job straight away.
  | { type: 'applyOutcome'; itemId: string; outcome: ApplyOutcomeInput }
  // Content script -> background: after "Sent", go to the next job.
  | { type: 'applyNext'; itemId: string }
  // Background -> content script: the preloaded tab is now the apply tab.
  | { type: 'applyActivate'; ctx: ApplyContext }

/** What a page in the apply tab needs to fill one prepared application. */
export interface ApplyContext {
  itemId: string
  plan: ApplyPlan
  /** 1-based position in the run, and the run's length. */
  position: number
  total: number
  /** False in the preloaded background tab: wait for applyActivate before filling. */
  active: boolean
  /** The person already pressed submit on this job: this page may be the thank-you page. */
  armed: boolean
}

/** The form's values when submit was pressed (the outcome's `answers` and `extra`). */
export interface SubmitSnapshot {
  answers: { questionId: string; value: string | string[] }[]
  extra: { question: string; value: string }[]
  resumeId: string | null
}

/**
 * The background's answer to `tailorAttach`: the saved CV, or why not (the
 * failure, for `failureText`, i18n/failure.ts).
 */
export type TailorAttachReply = { id: string; label: string } | { error: FailureInfo }

/** The answer to `scoreFitPage`: the quick fit, or the failure for `failureText`. */
export type ScoreFitPageReply = { fit: RatedFit } | { error: FailureInfo }

export function sendMsg<T = unknown>(msg: Msg): Promise<T> {
  return chrome.runtime.sendMessage(msg)
}
