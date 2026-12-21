// /v1/resumes: the person's CV files. The PDF lives in file storage. The
// server reads an uploaded CV into the profile unless saved as a file only
// and reports how far it got in `status`.

import type { TailoredResume } from '../profile'

export type ResumeSource = 'uploaded' | 'generated'
/**
 * Where our reading of an uploaded CV is, or our writing of a tailored one.
 * Uploaded: `pending` (stored, read once the server has AI), `learning`
 * (being read), `done` (what it adds is in the profile), `failed` (it
 * couldn't be read: a scan, or the reading failed), null for a file-only upload. Generated: `writing` (our
 * AI is tailoring it), then null, or `failed`; null for the others. Only the
 * server sets it.
 */
export type ResumeStatus = 'pending' | 'learning' | 'done' | 'failed' | 'writing'

/**
 * A CV in a list: no text bodies. A generated CV is built by the server
 * (POST /v1/resumes/master, /v1/resumes/tailored) and drawn by the client
 * that opens it: one with content but `hasFile` false is drawn with
 * @lazyhundred/cv and uploaded (PUT /v1/resumes/:id) before it is used.
 * GET /v1/resumes lists those without a file only with `?unfinished=true`
 * (clients installed before them download every CV's file). A CV without a
 * file is never the default; its first PDF makes it the default when there
 * is none.
 */
export type Resume = {
  id: string
  label: string
  source: ResumeSource
  fileName: string | null
  sizeBytes: number | null
  /** Download it with GET /v1/resumes/:id/file. */
  hasFile: boolean
  jobId: string | null
  templateId: string | null
  /** The uploaded CV this one was built from ("Edit in a design"): editing that upload opens this CV. */
  rebuiltFrom: string | null
  tags: string[]
  isDefault: boolean
  status: ResumeStatus | null
  createdAt: string
  updatedAt: string
}

/** GET /v1/resumes/:id */
export type ResumeDetail = Resume & {
  text: string | null
  /** The text with contact details (emails, phones, links) removed: what AI and companies may see. */
  textRedacted: string | null
  /** A generated CV's content (CvContent), to draw and re-edit it. */
  content: Record<string, unknown> | null
}

/**
 * A generated CV's content as the server stores it: what the CV shows (every
 * entry points back to the profile by id) plus, for a tailored one, the gaps:
 * what the job asks that the profile doesn't show, for the person's eyes, never printed.
 */
export type CvContent = TailoredResume & { gaps?: string[] }

/** POST /v1/resumes/master: the whole saved profile as a new CV, without a file yet. */
/** `fromResumeId`: the uploaded CV it rebuilds in this template, linked by `rebuiltFrom`. */
export type BuildMasterInput = { templateId: string; label: string; fromResumeId?: string }

/**
 * POST /v1/resumes/tailored: a CV for one job, written by our AI (202, status
 * `writing`). One of jobId (a job in the directory) or jobText (a posting's
 * words, at least 80 characters). The note is used for this CV only.
 */
export type TailorCvInput = { jobId?: string; jobText?: string; note?: string; templateId?: string }

/** GET /v1/resumes/:id/file: a short-lived download link. */
export type ResumeFileUrl = { url: string; expiresAt: string }

/**
 * POST /v1/resumes, as multipart/form-data, plus a `file` field (PDF, at most
 * 10 MB). On the wire `tags` and `content` are JSON strings and `isDefault` is
 * "true" or "false"; these are the values before that encoding.
 */
export type UploadResumeInput = {
  label: string
  source: ResumeSource
  tags?: string[]
  /** A generated CV's text. Ignored for an uploaded CV: the server reads the file. */
  text?: string
  content?: Record<string, unknown>
  jobId?: string
  templateId?: string
  isDefault?: boolean
}

/** PATCH /v1/resumes/:id. (A `status` sent by older extensions is accepted and ignored.) */
export type UpdateResumeInput = {
  label?: string
  tags?: string[]
  isDefault?: boolean
}

/**
 * PUT /v1/resumes/:id, as multipart/form-data with a new `file` (PDF): replaces
 * the CV's file and, for a generated CV, its content and design. The id stays,
 * so anything pointing at the CV keeps working. `content` is a JSON string on the wire.
 */
export type ReplaceResumeInput = {
  text?: string
  content?: Record<string, unknown>
  templateId?: string
}
