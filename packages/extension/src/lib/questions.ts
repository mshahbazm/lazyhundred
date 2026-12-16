import { needsContext } from '@lazyhundred/shared/fill'
import { BankAnswer } from './types'

// Preserve meaning: only casing, spacing and a trailing required marker differ.
export function normalizeQuestion(raw: string): string {
  return raw.normalize('NFC').toLowerCase().replace(/\s+/g, ' ').trim().replace(/\s*\*$/, '').trim()
}

// Prose is composed for this application, never reused as a universal answer.
// The rule is shared with the API's prefill.
export { needsContext }

// Older entries can contain AI-added aliases or merged answers. Those aliases
// have no approval provenance, so only a newly saved question or an unambiguous
// single original question is eligible for direct reuse.
export function savedQuestion(a: BankAnswer): string | undefined {
  return a.exactQuestion ?? (a.questionRaw.length === 1 ? a.questionRaw[0] : undefined)
}

export interface BankMatch {
  answer: BankAnswer
  score: number
  exact: boolean
}

export function matchQuestion(raw: string, bank: BankAnswer[]): BankMatch | null {
  const norm = normalizeQuestion(raw)
  if (!norm || needsContext(raw)) return null
  const answer = bank.find((a) => {
    if (a.answer.length > 160 || a.answer.includes('\n')) return false
    const original = savedQuestion(a)
    return original !== undefined && normalizeQuestion(original) === norm
  })
  return answer ? { answer, score: 1, exact: true } : null
}
