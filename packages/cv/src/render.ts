// Profile + CV content + template id -> the PDF, in the browser (jsPDF). The
// backend owns the content (built from the profile, or tailored by our AI);
// this draws it, so the dashboard and the extension make the same file.

import type { Profile, TailoredResume } from '@lazyhundred/shared/profile'
import { getTemplate, templateFormat } from './catalogue'
import { renderAts } from './renderers/ats'
import { renderEuropass } from './renderers/europass'
import { renderEuropassEditor } from './renderers/europassEditor'
import { renderLebenslauf } from './renderers/lebenslauf'

/** The CV as a PDF, base64 without the data: prefix. An unknown template id draws the default. */
export function renderCvPdf(profile: Profile, content: TailoredResume, templateId?: string | null): string {
  const tpl = getTemplate(templateId ?? undefined)
  // Regional formats are structurally different documents with their own renderers.
  if (templateFormat(tpl) === 'europass')
    return tpl.id === 'europass' ? renderEuropass(profile, content, tpl) : renderEuropassEditor(profile, content, tpl)
  if (templateFormat(tpl) === 'lebenslauf') return renderLebenslauf(profile, content, tpl)
  return renderAts(profile, content, tpl)
}

/** The same PDF as bytes, for an upload or a preview. */
export function renderCvPdfBytes(profile: Profile, content: TailoredResume, templateId?: string | null): Uint8Array<ArrayBuffer> {
  const bin = atob(renderCvPdf(profile, content, templateId))
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

/** "Ada-Lovelace-CV.pdf": the file name a company sees (the label when the profile has no name). */
export function cvFileName(profile: Profile, label: string): string {
  const name = [profile.identity.firstName, profile.identity.lastName].filter((s) => s.trim()).join(' ') || label
  return `${name} CV`.replace(/[^\p{L}\p{N}\- ]/gu, '').trim().replace(/\s+/g, '-').slice(0, 80) + '.pdf'
}
