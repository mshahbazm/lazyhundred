// Deterministic label -> profile value mapping (covers ~80% of every ATS form
// with zero AI), and the field patterns we never auto-answer. The rules live in
// @lazyhundred/shared/fill so the API's prefill (batch apply) and this page
// filler read a label the same way.

export { COVER_LETTER_FILE_RE, DEMOGRAPHIC_RE, RESUME_FILE_RE, isDirectQuestion, profileValueFor } from '@lazyhundred/shared/fill'
