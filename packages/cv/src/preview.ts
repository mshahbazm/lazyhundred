// A PDF -> page images (pdf.js), in the browser: template thumbnails and the
// CV viewer in every client. Works in a page (a real <canvas>) and in the
// extension's service worker (OffscreenCanvas). `pdfjs` is exported set up
// (its worker found by the bundler), for any other pdf.js use in a client.

import * as pdfjs from 'pdfjs-dist'
import workerUrl from 'pdfjs-dist/build/pdf.worker.min.mjs?url'

pdfjs.GlobalWorkerOptions.workerSrc = workerUrl

export { pdfjs }

/**
 * PDF pages as PNG data URLs — template previews, the CV viewer, and
 * the vision fallback for a scanned cover letter.
 *
 * A page (and the side panel) has a DOM and uses a real <canvas>; a service
 * worker has neither, so it takes the OffscreenCanvas path.
 */
export async function renderPdfPages(data: Uint8Array, targetWidth: number, maxPages = 4): Promise<string[]> {
  // pdf.js transfers its input to a worker. Keep the caller's bytes usable.
  const task = pdfjs.getDocument({ data: data.slice() })
  const doc = await task.promise
  try {
    const urls: string[] = []
    for (let i = 1; i <= Math.min(doc.numPages, maxPages); i++) {
      const page = await doc.getPage(i)
      const base = page.getViewport({ scale: 1 })
      const viewport = page.getViewport({ scale: targetWidth / base.width })
      const w = Math.ceil(viewport.width)
      const h = Math.ceil(viewport.height)

      if (typeof document !== 'undefined') {
        const canvas = document.createElement('canvas')
        canvas.width = w
        canvas.height = h
        await page.render({ canvas, canvasContext: canvas.getContext('2d')!, viewport }).promise
        urls.push(canvas.toDataURL('image/png'))
      } else {
        const canvas = new OffscreenCanvas(w, h)
        const ctx = canvas.getContext('2d') as unknown as CanvasRenderingContext2D
        await page.render({ canvas: canvas as unknown as HTMLCanvasElement, canvasContext: ctx, viewport }).promise
        urls.push(await blobToDataUrl(await canvas.convertToBlob({ type: 'image/png' })))
      }
    }
    return urls
  } finally {
    void task.destroy()
  }
}

/** OffscreenCanvas hands back a Blob, and a worker has no FileReader worth
 *  using — encode the bytes directly. */
async function blobToDataUrl(blob: Blob): Promise<string> {
  const bytes = new Uint8Array(await blob.arrayBuffer())
  let bin = ''
  // Chunked: String.fromCharCode with a whole page of pixels blows the stack.
  for (let i = 0; i < bytes.length; i += 0x8000) {
    bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  }
  return `data:image/png;base64,${btoa(bin)}`
}

/** First page only — the template picker's thumbnails. */
export async function renderPdfThumbnail(data: Uint8Array, targetWidth: number): Promise<string> {
  return (await renderPdfPages(data, targetWidth, 1))[0] ?? ''
}
