// The one response shape every /v1 route of the API (apps/backend) answers
// with, so success and failure always look the same and an error is always a
// stable `code` the client can translate. The Go side: apps/backend/api/api.go.

/** A successful response. */
export type ApiOk<T> = { ok: true; data: T }

/** A page of a list. Pass `nextCursor` back as `?cursor=` for the next page; null = last page. */
export type ApiPage<T> = { ok: true; data: T[]; nextCursor: string | null }

/** A failed response. `message` is for logs and developers; show users a translation of `code`. */
export type ApiError = {
  ok: false
  error: {
    code: ErrorCode
    message: string
    /** Per-field problems for VALIDATION_FAILED, keyed by dotted path ("data.identity.email"). */
    fields?: Record<string, string>
  }
}

/**
 * Every error code the API can return: the same list as apps/backend/api/api.go
 * (add a code there and here together). The client maps each code to a
 * translated message.
 */
export type ErrorCode =
  | 'UNAUTHENTICATED' // no valid session: sign in
  | 'FORBIDDEN' // signed in, but not allowed (e.g. a Pro feature on Free)
  | 'NOT_FOUND'
  | 'VALIDATION_FAILED' // the request body or query is malformed; see `fields`
  | 'VERSION_CONFLICT' // saved from another device since you last loaded: reload, then save
  | 'HANDLE_TAKEN' // that profile page address belongs to someone else
  | 'FILE_TOO_LARGE'
  | 'FILE_TYPE_NOT_ALLOWED'
  | 'STORAGE_UNAVAILABLE' // file storage is not configured on this server
  | 'PLAN_LIMIT' // the plan's allowance for this period is used up (or the plan has none): upgrade or wait
  | 'RATE_LIMITED'
  | 'AI_UNAVAILABLE' // this server has no AI configured
  | 'AI_FAILED' // the model failed or gave an answer that broke our rules, after a retry: try again
  | 'NO_WORK_HISTORY' // the profile has no work experience to judge a job fit by: add some first
  | 'INTERNAL' // our bug: logged on the server
