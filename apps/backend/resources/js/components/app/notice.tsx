// A short "done" line next to the action that did it ("Changes saved."), gone after a few seconds:
// the dashboard's stand-in for a toast.
import { CheckIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { cn } from '@/lib/cn'

export function useNotice() {
  const [text, setText] = useState<string | null>(null)
  useEffect(() => {
    if (!text) return
    const timer = setTimeout(() => setText(null), 3000)
    return () => clearTimeout(timer)
  }, [text])
  return { text, show: setText, clear: () => setText(null) }
}

export function Notice({ text, className }: { text: string | null; className?: string }) {
  if (!text) return null
  return (
    <p role="status" className={cn('flex items-center gap-1.5 text-sm text-success', className)}>
      <CheckIcon className="size-4 shrink-0" aria-hidden="true" />
      {text}
    </p>
  )
}
