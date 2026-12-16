// /v1/saved-jobs: jobs the person saved for later or dismissed (the
// extension's queue). Applied jobs live in /v1/applications.

export type SavedJobStatus = 'saved' | 'dismissed'

export type SavedJob = {
  id: string
  /** Set when the job is in our directory. */
  jobId: string | null
  url: string
  title: string | null
  company: string | null
  status: SavedJobStatus
  createdAt: string
  updatedAt: string
}

/**
 * PUT /v1/saved-jobs. One row per job (the directory job, else the page by
 * `urlKey`): saving it again updates it. `jobId`, when sent, must be a job in
 * the directory; otherwise it is found by URL.
 */
export type SaveJobInput = {
  url: string
  title?: string
  company?: string
  status: SavedJobStatus
  jobId?: string
}
