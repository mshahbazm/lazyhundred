/**
 * A short line saying how an action went ("Answer saved."), shown for a few seconds at the bottom of the
 * screen. `flash(text)` from anywhere; a page that uses it draws <Flash /> once.
 */
import { CheckIcon, CircleAlertIcon } from 'lucide-react'
import { useEffect, useSyncExternalStore } from 'react'

let current: { text: string; failed: boolean } | null = null
const listeners = new Set<() => void>()
const emit = () => listeners.forEach((l) => l())

export function flash(text: string, { failed = false } = {}) {
  current = { text, failed }
  emit()
}

export function Flash() {
  const shown = useSyncExternalStore(
    (l) => (listeners.add(l), () => listeners.delete(l)),
    () => current,
  )
  useEffect(() => {
    if (!shown) return
    const timer = setTimeout(() => {
      if (current === shown) {
        current = null
        emit()
      }
    }, 3500)
    return () => clearTimeout(timer)
  }, [shown])
  if (!shown) return null
  return (
    <div role="status" className="fixed inset-x-0 bottom-6 z-50 flex justify-center px-4">
      <p className="flex items-center gap-2 rounded-xl border bg-popover px-4 py-2.5 text-sm shadow-lg">
        {shown.failed ? (
          <CircleAlertIcon className="size-4 text-destructive" aria-hidden="true" />
        ) : (
          <CheckIcon className="size-4 text-brand" aria-hidden="true" />
        )}
        {shown.text}
      </p>
    </div>
  )
}
