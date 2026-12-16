// Local PDF -> page images (previews, the CV viewer) and plain text (the
// cover letter editor's import), entirely in the extension via pdf.js. CVs
// are never read here: our backend reads every uploaded CV.

import { pdfjs } from '@lazyhundred/cv/preview'

export { renderPdfPages, renderPdfThumbnail } from '@lazyhundred/cv/preview'

export async function extractPdfText(data: ArrayBuffer): Promise<string> {
  // Onboarding saves these bytes after extraction; scans reuse them to render.
  // Give the worker its own copy so transferring it cannot detach the original.
  const doc = await pdfjs.getDocument({ data: data.slice(0) }).promise
  const pages: string[] = []

  for (let i = 1; i <= doc.numPages; i++) {
    const page = await doc.getPage(i)
    const content = await page.getTextContent()

    // Rebuild reading order: group items into lines by their y position.
    const lines = new Map<number, { x: number; str: string }[]>()
    for (const item of content.items) {
      if (!('str' in item) || !item.str) continue
      const y = Math.round(item.transform[5])
      // Merge items within 2pt of an existing line (sub/superscripts, kerning).
      let key = y
      for (const existing of lines.keys()) {
        if (Math.abs(existing - y) <= 2) {
          key = existing
          break
        }
      }
      const line = lines.get(key) ?? []
      line.push({ x: item.transform[4], str: item.str })
      lines.set(key, line)
    }

    const ordered = [...lines.entries()]
      .sort((a, b) => b[0] - a[0]) // top of page first (PDF y grows upward)
      .map(([, items]) =>
        items
          .sort((a, b) => a.x - b.x)
          .map((it) => it.str)
          .join(' ')
          .replace(/\s+/g, ' ')
          .trim(),
      )
      .filter(Boolean)

    pages.push(ordered.join('\n'))
  }

  await doc.cleanup()
  return pages.join('\n\n').trim()
}
