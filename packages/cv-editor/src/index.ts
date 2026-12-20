// @lazyhundred/cv-editor: the CV editor both apps show (the dashboard's CV
// page, the extension's CVs tab). The CV as editable blocks beside its real
// PDF; the host saves what it hands back. React only; no network, no storage.

export { CvEditor, type CvEditorProps } from './CvEditor'
export type { CvContent } from './draft'
export { editorText, type EditorText } from './text'
