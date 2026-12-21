// CVs we make: built from the profile or tailored for a job by our backend
// (apps/backend resumes/), which owns their content, design and storage. The
// PDF is drawn here, in the browser, with the shared templates
// (@lazyhundred/cv, the dashboard's too), and uploaded as the CV's file: a CV
// the API holds as content only (tailored by our AI, for the person or their
// AI app) is drawn the first time it is opened or used. Apart from
// lib/account's index so the page script's bundle never carries the PDF
// engine; the side panel and the background import it.

import type { CvContent, TailorCvInput } from '@lazyhundred/shared'
import { cvFileName, renderCvPdf } from '@lazyhundred/cv'
import * as api from '../api'
import { ApiFailure } from '../api'
import { type ResumeVariant, needsDrawing } from '../types'
import * as account from './index'

/**
 * Draws a generated CV from its content and stores the PDF (PUT
 * /v1/resumes/:id). A new content or design is saved with the file it drew,
 * so the stored PDF always matches them.
 */
export async function drawCv(id: string, change: { content?: CvContent; templateId?: string } = {}): Promise<ResumeVariant> {
  const profile = await account.get('profile')
  const list = await account.update('resumes', (list) =>
    list.map((r) => {
      const content = change.content ?? r.content
      if (r.id !== id || !content) return r
      const templateId = change.templateId ?? r.templateId
      return {
        ...r,
        content,
        templateId,
        dataBase64: renderCvPdf(profile, content, templateId),
        fileName: cvFileName(profile, r.label),
      }
    }),
  )
  const drawn = list.find((r) => r.id === id)
  if (!drawn?.dataBase64) throw new ApiFailure('NOT_FOUND', 'No CV with content to draw')
  return drawn
}

/** A CV of the whole saved profile in one design: made by the API, drawn here. `from`: the upload it rebuilds. */
export async function buildMaster(templateId: string, label: string, from?: string): Promise<ResumeVariant> {
  const made = await account.takeResume(await api.buildMasterResume({ templateId, label, fromResumeId: from }))
  return drawCv(made.id)
}

/**
 * A CV for one job, written by our AI: waits while it is written (about a
 * minute), then draws it. Fails AI_UNAVAILABLE (no AI on the server), and
 * AI_FAILED when the writing failed or ran out of time (the CV stays listed
 * as such).
 */
export async function tailor(input: TailorCvInput): Promise<ResumeVariant> {
  const started = await account.takeResume(await api.tailorResume(input))
  const written = await account.awaitWriting(started.id)
  if (written.status) throw new ApiFailure('AI_FAILED', `The CV was not written (${written.status})`)
  return drawCv(written.id)
}

/**
 * Catches up with CVs our backend made while nobody looked: follows the ones
 * being written and draws the ones with content but no PDF yet. One failed
 * CV doesn't stop the others.
 */
export async function drawWaiting(): Promise<void> {
  const list = await account.get('resumes')
  await Promise.all(
    list.map(async (r) => {
      try {
        if (r.status === 'writing') {
          const written = await account.awaitWriting(r.id)
          if (!written.status) await drawCv(written.id)
        } else if (needsDrawing(r)) {
          await drawCv(r.id)
        }
      } catch (e) {
        console.warn('[shortlisted] CV drawing:', e)
      }
    }),
  )
}

/** The CV ready to attach: its PDF, drawn first when it has none yet. */
export async function withFile(r: ResumeVariant): Promise<ResumeVariant> {
  return needsDrawing(r) ? drawCv(r.id) : r
}
