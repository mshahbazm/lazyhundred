// /v1/profile: the person's profile, synced from the extension as one document.

export type Profile = {
  data: Record<string, unknown>
  /** Send back unchanged with the next save; the server rejects a save based on an older version. */
  version: number
  updatedAt: string
}

/** PUT /v1/profile. `version` is the one you loaded; omit it only for the very first save. */
export type SaveProfileInput = {
  data: Record<string, unknown>
  version?: number
}
