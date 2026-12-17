// How well a job fits the person (apps/backend `fit`): rated by our AI from
// an anonymized view of the profile, stored per person and job so every
// client shows the same fit, and rated again only after the profile or the
// job's text changed.
//
// POST /v1/jobs/{id}/fit `FitInput` → JobFit (a directory job).
// POST /v1/page-fit `PageFitInput` → JobFit (a page the extension is on, or
//   pasted text; a page that is a directory job is scored as that job).
// GET /v1/fits/{id} → JobFit: a new fit comes back `rating` (our AI works on
//   it on the queue); ask here until it is `done` or `failed`. Asking again
//   while it is rating returns that rating, at no cost.
// AI_UNAVAILABLE: the server has no AI yet. NO_WORK_HISTORY: the profile has
// no work experience to judge by. RATE_LIMITED: the day's new fits are used
// up (a stored one is always free).

/** quick: the score, verdict, strengths and gaps. full: also every requirement rated. */
export type FitDepth = 'quick' | 'full'

import type { ErrorCode } from '../api'

export type FitInput = { depth?: FitDepth }

export type PageFitInput = {
  depth?: FitDepth
  /** The page's address; leave out for pasted text. */
  url?: string
  /** The posting as the page shows it (80 to 100,000 characters). */
  text: string
}

/** One of the job's requirements, rated against the profile (a full fit). */
export type FitRequirement = {
  requirement: string
  mustHave: boolean
  /** How close the person's evidence is: unrelated evidence scores 3 at most. */
  relevance: 'direct' | 'transferable' | 'unrelated'
  /** 1-5. */
  score: number
  /** Quoted from the profile; empty when notShown. */
  evidence: string[]
  commentary: string
  /** The profile doesn't show this requirement at all. */
  notShown: boolean
}

type FitBase = {
  id: string
  /** The directory job scored; null for a page we don't list. */
  jobId: string | null
  depth: FitDepth
  strengths: string[]
  gaps: string[]
  /** Empty on a quick fit. */
  requirements: FitRequirement[]
  /** When the rating started, or when it was done or failed. */
  updatedAt: string
}

export type JobFit =
  | (FitBase & {
      status: 'done'
      /** 1-10. */
      score: number
      /** One honest sentence: apply or not, and how. */
      verdict: string
      failure: null
    })
  | (FitBase & {
      /** rating: ask again (GET /v1/fits/{id}). failed: failure says why; asking for the fit again starts over. */
      status: 'rating' | 'failed'
      score: null
      verdict: null
      failure: ErrorCode | null
    })

/** A fit our AI has rated. */
export type RatedFit = Extract<JobFit, { status: 'done' }>

/**
 * POST /v1/fit-evidence `FitEvidenceInput` → FitEvidence (Pro only): a gap the fit found, filled from the
 * person's own words. Our AI turns `said` into one CV bullet using only what they wrote, and it is saved on
 * the profile: on the experience `where` names, or the one it picks for 'auto', or the highlights for 'general'.
 * The fit is stale afterwards: ask for it again.
 */
export type FitEvidenceInput = {
  /** What the job asked for that the profile didn't show (a gap or a requirement). */
  gap: string
  /** The person's account of it, up to 1,200 characters. */
  said: string
  /** 'auto' (default), 'general', or the id of one of the profile's experiences. */
  where?: string
}

export type FitEvidence = {
  /** The experience it was added to; empty when added to the profile's highlights. */
  workId: string
  bullet: string
}
