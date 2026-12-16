import type { Messages } from '@/i18n'

/**
 * A failure from the server in words. Failures arrive as their error code (NOT_FOUND, RATE_LIMITED…,
 * see api/api.go); a code we have no words for is a failure on our side, and anything else (a sentence)
 * is a rule the form broke.
 */
export function errorText(t: Messages, error: string): string
export function errorText(t: Messages, error: string | undefined): string | undefined
export function errorText(t: Messages, error: string | undefined): string | undefined {
  if (!error) return undefined
  if (error in t.errors) return t.errors[error as keyof Messages['errors']]
  return /^[A-Z_]+$/.test(error) ? t.errors.generic : t.errors.VALIDATION_FAILED
}
