// The one client for the LazyHundred API (apps/backend, under /v1). Every call to our backend
// goes through here: it adds the session token, reads the standard response
// envelope, and turns every failure into an ApiFailure with a stable code the
// UI translates. Nothing else in the extension talks to our servers.
//
// The API is the truth for everything about the person: profile, CVs, answers,
// applications, saved jobs, plan. The extension is one interface to it, like
// the website. Nothing is shared with a company unless they opt in.

import type {
  AddPendingQuestionInput,
  ApplyOutcomeInput,
  ApplyPlan,
  CapturedFormInput,
  CoverLetter,
  CoverLetterInput,
  PageAnswers,
  PageAnswersInput,
  PreparedStatus,
  PreparedSummary,
  QueueResult,
  Answer,
  AnswerUsedInput,
  ApiError,
  ApiOk,
  ApiPage,
  Application,
  ErrorCode,
  FitDepth,
  FitEvidence,
  FitEvidenceInput,
  JobDetail,
  JobFit,
  EarlyAccess,
  JobSummary,
  BuildMasterInput,
  ListJobsQuery,
  Me,
  NewerJobs,
  PageFitInput,
  PendingQuestion,
  PlanStatus,
  Profile,
  RatedFit,
  RecordApplicationInput,
  ReplaceResumeInput,
  ReportJobInput,
  Resume,
  ResumeDetail,
  ResumeFileUrl,
  SavedJob,
  SaveAnswerInput,
  SaveJobInput,
  SaveProfileInput,
  TailorCvInput,
  UpdateAnswerInput,
  UpdateApplicationInput,
  UpdateResumeInput,
  UploadResumeInput,
} from '@lazyhundred/shared'
import * as store from './store'
import { sendMsg } from './messaging'
import type { AuthState, JobListItem, JobsCacheEntry } from './types'

/** The production API: what every production build (`bun run build`) talks to. */
const PRODUCTION_API_URL = 'https://api.lazyhundred.com'

/** Where the API lives. Production builds: the production API. Dev builds: VITE_API_URL, else the local dev server. */
export const API_URL = (
  import.meta.env.MODE === 'production' ? PRODUCTION_API_URL : import.meta.env.VITE_API_URL || 'http://localhost:8000'
).replace(/\/+$/, '')

/** Where the person signs in with Google or LinkedIn (the dashboard's address, where Google returns). Dev builds: VITE_APP_URL, else API_URL. */
export const APP_URL = (
  import.meta.env.MODE === 'production' ? 'https://lazyhundred.com' : import.meta.env.VITE_APP_URL || API_URL
).replace(/\/+$/, '')

/** Codes the UI can show a message for: the API's own, plus the client-side ones. */
export type FailureCode = ErrorCode | 'OFFLINE' | 'CANCELLED'

export class ApiFailure extends Error {
  constructor(
    readonly code: FailureCode,
    message: string = code,
    readonly fields?: Record<string, string>,
  ) {
    super(message)
    this.name = 'ApiFailure'
  }
}

type Query = Record<string, string | number | boolean | string[] | undefined>

function toQueryString(query?: Query): string {
  if (!query) return ''
  const qs = new URLSearchParams()
  for (const [k, v] of Object.entries(query)) {
    if (v === undefined || v === '' || (Array.isArray(v) && !v.length)) continue
    qs.set(k, Array.isArray(v) ? v.join(',') : String(v))
  }
  const s = qs.toString()
  return s ? `?${s}` : ''
}

type Body = unknown
type SendInit = { signal?: AbortSignal; body?: Body; query?: Query; token?: string | null }

async function send(method: string, path: string, init: SendInit) {
  const headers: Record<string, string> = {}
  if (init.token) headers.Authorization = `Bearer ${init.token}`
  // FormData sets its own multipart content type (with the boundary).
  const isForm = init.body instanceof FormData
  if (init.body !== undefined && !isForm) headers['Content-Type'] = 'application/json'
  try {
    return await fetch(`${API_URL}${path}${toQueryString(init.query)}`, {
      method,
      signal: init.signal,
      headers,
      body: init.body === undefined ? undefined : isForm ? (init.body as FormData) : JSON.stringify(init.body),
      credentials: 'omit', // the token is the only credential; no cookies
    })
  } catch {
    init.signal?.throwIfAborted()
    throw new ApiFailure('OFFLINE', `Can't reach ${API_URL}`)
  }
}

// The worker cannot message itself. It registers its own handler here.
let sessionExpired = () => {
  void sendMsg({ type: 'syncSession' }).catch(() => undefined)
}
export function onSessionExpired(handler: () => void) {
  sessionExpired = handler
}

/** A signed-in call to one of our /v1 routes. Signs the person out if the session is gone. */
async function call<T>(method: string, path: string, init: Omit<SendInit, 'token'> & { guestOk?: boolean } = {}): Promise<T> {
  const auth = await store.get('auth')
  // The job directory (guestOk) answers people who aren't signed in, capped like the public board.
  if (!auth && !init.guestOk) throw new ApiFailure('UNAUTHENTICATED', 'Not signed in')
  const res = await send(method, path, { ...init, token: auth?.token })
  const json = (await res.json().catch(() => null)) as (ApiOk<T> & Partial<ApiPage<unknown>>) | ApiError | null
  if (!json) throw new ApiFailure('INTERNAL', `Bad response (${res.status})`)
  // Ignore an old request that completed after an account switch.
  if ((await store.get('auth'))?.token !== auth?.token) throw new ApiFailure('UNAUTHENTICATED')
  if (!json.ok) {
    if (json.error.code === 'UNAUTHENTICATED' && auth) sessionExpired()
    throw new ApiFailure(json.error.code, json.error.message, json.error.fields)
  }
  return json as unknown as T
}

const data = async <T>(method: string, path: string, init?: Omit<SendInit, 'token'> & { guestOk?: boolean }) =>
  (await call<ApiOk<T>>(method, path, init)).data

/** Every page of a growing list, in order (lists people keep small enough to hold). */
async function allPages<T>(path: string, query: Query = {}): Promise<T[]> {
  const items: T[] = []
  let cursor: string | undefined
  do {
    const res = await call<ApiPage<T>>('GET', path, { query: { ...query, cursor, limit: 100 } })
    items.push(...res.data)
    cursor = res.nextCursor ?? undefined
  } while (cursor)
  return items
}

// ---------------------------------------------------------------------------
// Sign-in: Google or LinkedIn in a browser window, ending on a bearer token.
// Before sign-in there is no token, so the first read of the account is here
// rather than through `call`.

/** The ways to sign in: each a page on the dashboard's address that ends on our extension's redirect. */
export type SignInProvider = 'google' | 'linkedin'

// The worker keeps this display hint only in browser-session memory.
// Entitlements are always enforced by our API, including for older clients.
type BrowserSession = AuthState & { access?: Pick<PlanStatus, 'plan' | 'expiresAt'> }

/** "Continue with Google" or "Continue with LinkedIn": a browser sign-in window that ends on our extension's redirect. */
export async function signInWith(provider: SignInProvider): Promise<BrowserSession> {
  const redirect = chrome.identity.getRedirectURL()
  let final: string | undefined
  try {
    final = await chrome.identity.launchWebAuthFlow({
      url: `${APP_URL}/app/auth/${provider}/extension?redirect=${encodeURIComponent(redirect)}`,
      interactive: true,
    })
  } catch {
    throw new ApiFailure('CANCELLED', 'Sign-in window closed')
  }
  const hash = new URLSearchParams(new URL(final ?? redirect).hash.slice(1))
  const token = hash.get('token')
  if (!token) throw new ApiFailure('UNAUTHENTICATED', hash.get('error') ?? 'Sign-in failed')
  // Confirm the session in the browser profile even when the OAuth
  // window did not share its cookie with regular tabs.
  const auth = await browserSession(token, 'sync')
  if (!auth) throw new ApiFailure('UNAUTHENTICATED')
  return auth
}

// Gecko assigns a different moz-extension origin to every install. Prove
// ownership of our fixed identity redirect without opening a sign-in window.
async function firefoxProof(): Promise<string> {
  const redirect = chrome.identity.getRedirectURL()
  const final = await chrome.identity.launchWebAuthFlow({
    url: `${APP_URL}/app/auth/extension/firefox?redirect=${encodeURIComponent(redirect)}`,
    interactive: false,
  })
  const proof = final?.startsWith(redirect + '#') && new URLSearchParams(new URL(final).hash.slice(1)).get('proof')
  if (!proof) throw new ApiFailure('UNAUTHENTICATED')
  return proof
}

/** Only the worker contacts this dashboard route. The browser supplies its
 * HttpOnly cookie. Normal /v1 requests remain bearer-only. */
export async function browserSession(token: string | undefined, action: 'sync' | 'sign-out'): Promise<BrowserSession | null> {
  const headers: Record<string, string> = { 'X-LazyHundred-Session': action, Accept: 'application/json' }
  if (import.meta.env.FIREFOX) headers['X-LazyHundred-Proof'] = await firefoxProof()
  if (token) headers.Authorization = `Bearer ${token}`
  const res = await fetch(`${APP_URL}/app/auth/extension/session`, {
    method: 'POST',
    credentials: 'include',
    redirect: 'error',
    cache: 'no-store',
    signal: AbortSignal.timeout(8000),
    headers,
  })
  if (!res.ok) throw new ApiFailure('INTERNAL')
  const json = (await res.json()) as ApiOk<BrowserSession | null>
  if (!json.ok || (json.data !== null && (!json.data?.token || !json.data.userId))) throw new ApiFailure('INTERNAL')
  return json.data
}

// ---------------------------------------------------------------------------
// Account

export const getMe = () => data<Me>('GET', '/v1/me')

// ---------------------------------------------------------------------------
// Jobs (signed-in only)

export type JobsPage = Omit<JobsCacheEntry, 'at'>

export async function listJobs(query: Partial<ListJobsQuery>, signal?: AbortSignal): Promise<JobsPage> {
  const res = await call<ApiPage<JobSummary> & { earlyAccess?: EarlyAccess; profileMatches?: number; moreMatches?: boolean }>(
    'GET', '/v1/jobs', { query: query as Query, signal, guestOk: true })
  const { data: items, nextCursor, earlyAccess } = res
  // Where a Free list's profile matches end and more are on Pro: before the first job past them.
  const moreMatchesAt = res.moreMatches ? (items[res.profileMatches ?? 0]?.id ?? 'end') : undefined
  if (!earlyAccess) return { items, nextCursor, moreMatchesAt }
  // Merge once per page so saves, dismissals and pagination preserve row order.
  const { previews, ...counts } = earlyAccess
  const rows: JobListItem[] = [...items]
  for (const preview of previews) rows.splice(preview.position, 0, preview)
  return { items: rows, nextCursor, earlyAccess: counts, moreMatchesAt }
}

export const getJob = (id: string) => data<JobDetail>('GET', `/v1/jobs/${id}`, { guestOk: true })
export const reportJob = (id: string, input: ReportJobInput) => data<unknown>('POST', `/v1/jobs/${id}/report`, { body: input })

export async function listSavedJobs(cursor?: string): Promise<{ items: SavedJob[]; nextCursor: string | null }> {
  const res = await call<ApiPage<SavedJob>>('GET', '/v1/saved-jobs', { query: { status: 'saved', cursor } })
  return { items: res.data, nextCursor: res.nextCursor }
}

/** How often to ask after a rating, and how long before giving up on it (it may still finish; asking again is free). */
const FIT_POLL_MS = 1500
const FIT_WAIT_MS = 5 * 60 * 1000

/**
 * Follows a fit our AI rates on the queue (status `rating`) until it is done: the rated fit, or an ApiFailure
 * with why it failed.
 */
async function rated(fit: JobFit): Promise<RatedFit> {
  const until = Date.now() + FIT_WAIT_MS
  for (;;) {
    if (fit.status === 'done') return fit
    if (fit.status === 'failed') throw new ApiFailure(fit.failure ?? 'AI_FAILED')
    if (Date.now() > until) throw new ApiFailure('AI_FAILED')
    await new Promise((r) => setTimeout(r, FIT_POLL_MS))
    fit = await data<JobFit>('GET', `/v1/fits/${fit.id}`)
  }
}

/** How well a directory job fits the person, by our AI: stored on the account, so asking again is free. */
export const scoreJobFit = async (id: string, depth: FitDepth) =>
  rated(await data<JobFit>('POST', `/v1/jobs/${id}/fit`, { body: { depth } }))
/** Fills a gap in a fit from the person's own words (Pro): our AI saves one bullet on their profile. */
export const addFitEvidence = (input: FitEvidenceInput) => data<FitEvidence>('POST', '/v1/fit-evidence', { body: input })
/** How well the job on a page (or pasted text, without `url`) fits the person. */
export const scorePageFit = async (input: PageFitInput) => rated(await data<JobFit>('POST', '/v1/page-fit', { body: input }))

/** Save or dismiss a job (by URL; `jobId` when it's one of ours). */
export const markJob = (input: SaveJobInput) => data<SavedJob>('PUT', '/v1/saved-jobs', { body: input })
export const unmarkJob = (savedId: string) => data<null>('DELETE', `/v1/saved-jobs/${savedId}`)
/** Un-save a directory job by its id. */
export const unsaveJob = (jobId: string) => data<null>('DELETE', `/v1/saved-jobs/job/${jobId}`)

// ---------------------------------------------------------------------------
// Plan

export const getPlanStatus = () => data<PlanStatus>('GET', '/v1/me/plan')
/** How many matching jobs a free account can't see yet (0 on paid plans). */
export const getNewerJobs = (query: Partial<ListJobsQuery>) => data<NewerJobs>('GET', '/v1/jobs/newer', { query: query as Query })

// ---------------------------------------------------------------------------
// Profile: one document, saved whole. Send back the version you loaded.

/** The saved profile, or null before the first save. */
export async function getProfile(): Promise<Profile | null> {
  try {
    return await data<Profile>('GET', '/v1/profile')
  } catch (e) {
    if (e instanceof ApiFailure && e.code === 'NOT_FOUND') return null
    throw e
  }
}
export const saveProfile = (input: SaveProfileInput) => data<Profile>('PUT', '/v1/profile', { body: input })

// ---------------------------------------------------------------------------
// Answer bank

export const listAnswers = () => data<Answer[]>('GET', '/v1/answers')
export const saveAnswer = (input: SaveAnswerInput) => data<Answer>('PUT', '/v1/answers', { body: input })
export const updateAnswer = (id: string, input: UpdateAnswerInput) => data<Answer>('PATCH', `/v1/answers/${id}`, { body: input })
export const deleteAnswer = (id: string) => data<null>('DELETE', `/v1/answers/${id}`)
export const markAnswerUsed = (id: string, input: AnswerUsedInput) => data<Answer>('POST', `/v1/answers/${id}/used`, { body: input })

// ---------------------------------------------------------------------------
// Questions waiting for an answer

export const listPendingQuestions = () => data<PendingQuestion[]>('GET', '/v1/pending-questions')
export const addPendingQuestion = (input: AddPendingQuestionInput) =>
  data<PendingQuestion>('POST', '/v1/pending-questions', { body: input })
export const deletePendingQuestion = (id: string) => data<null>('DELETE', `/v1/pending-questions/${id}`)

// ---------------------------------------------------------------------------
// CVs: the PDF goes up as multipart; it comes back through a short-lived link.

/** Every CV, those with no PDF yet too (being written, or to draw here: lib/account/cvs). */
export const listResumes = () => data<Resume[]>('GET', '/v1/resumes?unfinished=true')
export const getResume = (id: string) => data<ResumeDetail>('GET', `/v1/resumes/${id}`)
export const updateResume = (id: string, input: UpdateResumeInput) => data<Resume>('PATCH', `/v1/resumes/${id}`, { body: input })
export const deleteResume = (id: string) => data<null>('DELETE', `/v1/resumes/${id}`)

/** A CV of the whole saved profile in a template: content only, the client draws and uploads its PDF. */
export const buildMasterResume = (input: BuildMasterInput) => data<Resume>('POST', '/v1/resumes/master', { body: input })
/** A CV for one job, written by our AI: comes back `writing`; follow it with getResume. */
export const tailorResume = (input: TailorCvInput) => data<Resume>('POST', '/v1/resumes/tailored', { body: input })

/** A PDF plus its fields as multipart form data (non-string fields as JSON, as the API expects). */
function pdfForm(fields: Record<string, unknown>, pdf: Uint8Array, fileName: string): FormData {
  const form = new FormData()
  form.set('file', new Blob([pdf as BlobPart], { type: 'application/pdf' }), fileName)
  for (const [key, value] of Object.entries(fields)) {
    if (value === undefined) continue
    form.set(key, typeof value === 'string' ? value : JSON.stringify(value))
  }
  return form
}

export const uploadResume = (input: UploadResumeInput, pdf: Uint8Array, fileName: string) =>
  data<Resume>('POST', '/v1/resumes', { body: pdfForm(input, pdf, fileName) })

/** A new PDF (and content) for an existing CV; the id stays. */
export const replaceResume = (id: string, input: ReplaceResumeInput, pdf: Uint8Array, fileName: string) =>
  data<Resume>('PUT', `/v1/resumes/${id}`, { body: pdfForm(input, pdf, fileName) })

/** A CV's PDF bytes. */
export async function downloadResume(id: string): Promise<Uint8Array> {
  const { url } = await data<ResumeFileUrl>('GET', `/v1/resumes/${id}/file`)
  let res: Response
  try {
    res = await fetch(url, { credentials: 'omit' })
  } catch {
    throw new ApiFailure('OFFLINE', `Can't download the CV`)
  }
  if (!res.ok) throw new ApiFailure(res.status === 404 ? 'NOT_FOUND' : 'INTERNAL', `CV download failed (${res.status})`)
  return new Uint8Array(await res.arrayBuffer())
}

// ---------------------------------------------------------------------------
// Applications

export const listApplications = () => allPages<Application>('/v1/applications')
export const recordApplication = (input: RecordApplicationInput) => data<Application>('POST', '/v1/applications', { body: input })
export const updateApplication = (id: string, input: UpdateApplicationInput) =>
  data<Application>('PATCH', `/v1/applications/${id}`, { body: input })
export const deleteApplication = (id: string) => data<null>('DELETE', `/v1/applications/${id}`)

// ---------------------------------------------------------------------------
// Prepared applications (/v1/apply): the queue an AI fills ahead of time, which
// the batch runner opens one by one. The person always presses submit.

/** The queue, optionally only some statuses. */
export const listQueue = (status?: PreparedStatus[]) =>
  data<PreparedSummary[]>('GET', '/v1/apply/queue', { query: { status } })
/** One item's full plan, without claiming it (used to preload the next tab). */
export const getPlan = (id: string) => data<ApplyPlan>('GET', `/v1/apply/queue/${id}`)
/** Claims an item for this run (status → applying) and returns its plan. */
export const startItem = (id: string) => data<ApplyPlan>('POST', `/v1/apply/queue/${id}/start`, { body: {} })
/** The questions found on the page, when the form couldn't be read ahead of time. */
export const postCaptured = (id: string, input: CapturedFormInput) =>
  data<ApplyPlan>('POST', `/v1/apply/queue/${id}/captured`, { body: input })
export const postOutcome = (id: string, input: ApplyOutcomeInput) =>
  data<PreparedSummary>('POST', `/v1/apply/queue/${id}/outcome`, { body: input })
export const removeQueued = (id: string) => data<null>('DELETE', `/v1/apply/queue/${id}`)
export const queueJobs = (jobIds: string[]) => data<QueueResult[]>('POST', '/v1/apply/queue', { body: { jobIds } })

// ---------------------------------------------------------------------------
// Our AI while applying: answers for the form on a page, and cover letters.
// Nothing is saved: the person checks what we wrote and presses submit.

/** Answers for the fields on a page nothing we know filled, and corrections to filled ones. */
export const answerPage = (input: PageAnswersInput) => data<PageAnswers>('POST', '/v1/apply/page-answers', { body: input })
/** A cover letter to edit: for a job (a directory job or a page's text), or general when neither is given. */
export const writeCoverLetter = (input: CoverLetterInput) => data<CoverLetter>('POST', '/v1/cover-letters', { body: input })
