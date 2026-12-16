// @lazyhundred/cv: our CV templates and the one way a CV becomes a PDF, for
// every client (the dashboard, the extension). Pure: profile + content +
// template id in, PDF out; no network, no storage. Subpaths:
//   @lazyhundred/cv            renderCvPdf, cvFileName, masterContent, the catalogue
//   @lazyhundred/cv/catalogue  the catalogue alone (no jsPDF: page scripts)
//   @lazyhundred/cv/preview    PDF -> page images (pdf.js), for previews

export * from './catalogue'
export { masterContent } from './master'
export { cvFileName, renderCvPdf, renderCvPdfBytes } from './render'
