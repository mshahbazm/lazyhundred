// /v1/applications: the application tracker. One row per job (the directory
// job, else the page by `urlKey`), with every status change kept as an event.

export type ApplicationStatus = 'draft' | 'applied' | 'interviewing' | 'offer' | 'hired' | 'rejected' | 'withdrawn'

/** `auto`: sent for the person by auto-apply (counts against the plan's allowance). */
export type ApplicationSource = 'extension' | 'mcp' | 'manual' | 'auto'

export type Application = {
  id: string
  /** Set when the job is in our directory. */
  jobId: string | null
  url: string
  title: string | null
  company: string | null
  ats: string | null
  status: ApplicationStatus
  source: ApplicationSource
  resumeId: string | null
  coverLetter: string | null
  answers: { question: string; answer: string }[]
  notes: string | null
  appliedAt: string | null
  statusChangedAt: string
  createdAt: string
  updatedAt: string
}

/**
 * POST /v1/applications. The same job again (found by URL, or the same
 * `urlKey`) updates the one row: fields sent overwrite, fields left out stay. Without `status`, a new
 * row is 'applied' and an existing 'draft' becomes 'applied'; any other
 * existing status is kept. A `resumeId` must be one of the person's CVs.
 */
export type RecordApplicationInput = {
  /** A web page (http or https) only. */
  url: string
  title?: string
  company?: string
  ats?: string
  status?: ApplicationStatus
  source: ApplicationSource
  resumeId?: string
  coverLetter?: string
  answers?: { question: string; answer: string }[]
  notes?: string
  /** ISO time with an offset. */
  appliedAt?: string
}

/** PATCH /v1/applications/:id. A status change is recorded as an event; null clears a field. */
export type UpdateApplicationInput = {
  status?: ApplicationStatus
  notes?: string | null
  resumeId?: string | null
  coverLetter?: string | null
}
