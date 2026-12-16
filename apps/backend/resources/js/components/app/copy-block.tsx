/**
 * Text to copy with a Copy button that says "Copied" for a moment, in one of two looks used across the
 * dashboard: code (a command or an address) on a dark terminal panel, or words to paste into an AI app
 * (a prompt) on a soft violet card.
 */
import { CheckIcon, CopyIcon, QuoteIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { useT } from '@/i18n'
import { cn } from '@/lib/cn'

export function CopyButton({ value, onDark, className }: { value: string; onDark?: boolean; className?: string }) {
  const t = useT()
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle')
  useEffect(() => {
    if (state !== 'copied') return
    const timer = setTimeout(() => setState('idle'), 1600)
    return () => clearTimeout(timer)
  }, [state])
  // Inside a promise, so a browser without the clipboard API (no https) lands on the failure too.
  const copy = () =>
    Promise.resolve(value)
      .then((v) => navigator.clipboard.writeText(v))
      .then(
        () => setState('copied'),
        () => setState('failed'),
      )
  return (
    <span className="flex shrink-0 flex-col items-end gap-1">
      <Button
        type="button"
        size="sm"
        variant={onDark ? 'ghost' : 'outline'}
        className={cn(
          'shrink-0',
          onDark &&
            'border border-white/15 bg-white/5 text-white/80 hover:bg-white/15 hover:text-white focus-visible:border-white/40 focus-visible:ring-white/30',
          className,
        )}
        onClick={() => void copy()}
      >
        {state === 'copied' ? <CheckIcon className={onDark ? undefined : 'text-success'} /> : <CopyIcon />}
        {/* Only the icon on a phone, so the text keeps the width. */}
        <span className="max-sm:sr-only">{state === 'copied' ? t.common.copied : t.common.copy}</span>
      </Button>
      {state === 'failed' && (
        <span role="alert" className={cn('max-w-56 text-right text-xs', onDark ? 'text-white/70' : 'text-destructive')}>
          {t.common.copyFailed}
        </span>
      )}
    </span>
  )
}

/**
 * `command`: a line to run in a terminal (shown after a muted `$`); `address`: a URL or other code, on the
 * same dark panel without the `$`; `prompt`: plain words to paste into an AI app.
 */
export function CopyBlock({ text, kind }: { text: string; kind: 'command' | 'address' | 'prompt' }) {
  if (kind === 'prompt') {
    return (
      <div className="flex items-start gap-3 rounded-lg border-l-3 border-ai bg-ai-soft py-2 pr-2 pl-3">
        <QuoteIcon className="mt-1.5 size-3.5 shrink-0 text-ai" aria-hidden="true" />
        <p className="min-w-0 flex-1 py-1 text-sm leading-relaxed break-words text-foreground select-all">{text}</p>
        <CopyButton value={text} />
      </div>
    )
  }
  return (
    <div className="flex items-start gap-2 rounded-lg bg-ink-panel py-1.5 pr-1.5 pl-3.5 shadow-xs">
      <p className="min-w-0 flex-1 py-1 font-mono text-xs leading-5 break-words text-white/90">
        {kind === 'command' && (
          <span className="mr-2 text-white/40 select-none" aria-hidden="true">
            $
          </span>
        )}
        <span className="select-all">{text}</span>
      </p>
      <CopyButton value={text} onDark />
    </div>
  )
}
