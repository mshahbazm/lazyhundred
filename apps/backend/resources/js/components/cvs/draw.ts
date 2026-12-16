/**
 * Drawing a generated CV in the browser with the shared templates (@lazyhundred/cv, the extension's too) and
 * storing the PDF. The server owns the content (built from the profile, or tailored by our AI); the page draws
 * it and uploads the file with the content and design it drew (POST /app/cvs/{id}/file), so the stored PDF
 * always matches the content. The templates (jsPDF, fonts, pdf.js) load on first use: they are big, and most
 * visits to the page draw nothing.
 */
import { router } from '@inertiajs/react'
import type { Profile, TailoredResume } from '@lazyhundred/shared/profile'
import { ActionError } from '@/lib/actions'
import { pageHref } from '@/lib/me'

/** A generated CV's content as stored: what it shows, plus the gaps a tailoring found (never printed). */
export type CvContent = TailoredResume & { gaps?: string[] }

/** The CV as PDF bytes. */
export async function drawCv(profile: Profile, content: CvContent, templateId: string | null): Promise<Uint8Array<ArrayBuffer>> {
  const { renderCvPdfBytes } = await import('@lazyhundred/cv')
  return renderCvPdfBytes(profile, content, templateId)
}

/** A PDF's pages as images (previews, thumbnails). */
export async function pagesOf(pdf: Uint8Array, width: number, maxPages?: number): Promise<string[]> {
  const { renderPdfPages } = await import('@lazyhundred/cv/preview')
  return renderPdfPages(pdf, width, maxPages)
}

/** The master CV's content from the profile: what thumbnails show. */
export async function masterOf(profile: Profile): Promise<CvContent> {
  const { masterContent } = await import('@lazyhundred/cv')
  return masterContent(profile)
}

/**
 * Draws the CV and stores it. Async in Inertia's terms: the page's polling reloads don't cancel it. Fails with
 * the server's code (an ActionError), as the page's other changes do.
 */
export async function drawAndStore(
  id: string,
  profile: Profile,
  label: string,
  content: CvContent,
  templateId: string | null,
): Promise<void> {
  const { cvFileName, renderCvPdfBytes } = await import('@lazyhundred/cv')
  const pdf = renderCvPdfBytes(profile, content, templateId)
  await new Promise<void>((resolve, reject) =>
    router.post(
      pageHref(`/cvs/${id}/file`),
      {
        file: new File([pdf], cvFileName(profile, label), { type: 'application/pdf' }),
        content: JSON.stringify(content),
        ...(templateId ? { templateId } : {}),
      },
      {
        forceFormData: true,
        preserveScroll: true,
        preserveState: true,
        async: true,
        onSuccess: () => resolve(),
        onError: (errors) => {
          const [field, code] = Object.entries(errors)[0] ?? ['', 'VALIDATION_FAILED']
          reject(new ActionError(String(code), field))
        },
        onCancel: () => reject(new ActionError('CANCELLED', '')),
      },
    ),
  )
}
