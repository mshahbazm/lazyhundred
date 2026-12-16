import { useCallback, useState } from 'react'

/**
 * Show a choice as soon as it's made. Pass the returned callback to Inertia's onFinish:
 * once that request succeeds or fails the page is authoritative again. A cancelled request
 * finishing after another choice must leave the newer selection alone.
 */
export function usePendingSearch<T extends object>() {
  const [pending, setPending] = useState<T | null>(null)
  const begin = useCallback((next: T) => {
    setPending(next)
    return () => setPending((latest) => (latest === next ? null : latest))
  }, [])
  return [pending, begin] as const
}
