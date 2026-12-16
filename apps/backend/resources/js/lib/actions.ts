// A change the page asks the server for (save, upload, delete), as an Inertia visit that comes back to
// the same page with fresh props. Pages hold the state of each one (busy, the error) through useAction.
import { router, type Page } from '@inertiajs/core'
import { useState } from 'react'
import type { Messages } from '@/i18n'
import { errorText } from './errors'
import { pageHref } from './me'

/** A failed action: the code the server sent back under a field (see api.FormFailure), or a rule the form broke. */
export class ActionError extends Error {
  constructor(
    readonly code: string,
    readonly field: string,
  ) {
    super(code)
  }
}

/** A failure in words the person can act on, in their language. */
export function errorMessage(t: Messages, error: unknown): string {
  return error instanceof ActionError ? errorText(t, error.code) : t.errors.generic
}

type Method = 'post' | 'put' | 'patch' | 'delete'
export type Visit = { method: Method; url: string; data?: Record<string, unknown>; files?: boolean }

/**
 * One kind of change, for a page: `mutate(input)` sends it, `isPending` and `error` say how it went.
 * `visit` turns the input into the request (a dashboard path: "/cvs/123").
 */
export function useAction<I>(visit: (input: I) => Visit) {
  const [isPending, setPending] = useState(false)
  const [error, setError] = useState<ActionError | null>(null)

  const mutateAsync = (input: I) =>
    new Promise<Page>((resolve, reject) => {
      const v = visit(input)
      setPending(true)
      setError(null)
      router.visit(pageHref(v.url), {
        method: v.method,
        data: v.data as never,
        forceFormData: v.files,
        preserveScroll: true,
        preserveState: true,
        onSuccess: (page) => resolve(page),
        onError: (errors) => {
          const [field, code] = Object.entries(errors)[0] ?? ['', 'VALIDATION_FAILED']
          const failure = new ActionError(String(code), field)
          setError(failure)
          reject(failure)
        },
        onCancel: () => reject(new ActionError('CANCELLED', '')),
        onFinish: () => setPending(false),
      })
    })

  return {
    mutateAsync,
    mutate: (input: I, then?: { onSuccess?: (page: Page) => void; onError?: (error: unknown) => void }) =>
      void mutateAsync(input).then(then?.onSuccess, (e: unknown) => then?.onError?.(e)),
    isPending,
    error,
    reset: () => setError(null),
  }
}
