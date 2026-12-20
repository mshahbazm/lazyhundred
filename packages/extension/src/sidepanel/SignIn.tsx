// Signing in from the panel: Continue with Google or LinkedIn (the only ways
// in). Used wherever a signed-out person meets something that needs an account:
// banners on the job list and job page, and the empty state of each other tab.

import { useState, type ReactNode } from 'react'
import { useContent } from '../i18n'
import * as api from '../lib/api'
import { sendMsg } from '../lib/messaging'
import { Button } from './ui'
import { ErrLine } from './wizard/shell'
import { Mascot } from './Mascot'

export function SignInButtons({ compact }: { compact?: boolean }) {
  const t = useContent('start')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const signIn = async (provider: api.SignInProvider) => {
    setBusy(true)
    setError('')
    try {
      const reply = await sendMsg<{ userId?: string; error?: { api?: api.FailureCode } }>({ type: 'signIn', provider })
      if (!reply?.userId) throw new api.ApiFailure(reply?.error?.api ?? 'INTERNAL')
    } catch (e) {
      const code = e instanceof api.ApiFailure ? e.code : 'other'
      setError((t.errors as Record<string, string>)[code] ?? t.errors.other)
    } finally {
      setBusy(false)
    }
  }
  const size = compact ? 'md' : 'lg'
  return (
    <div className="flex flex-col gap-2">
      <Button variant="ghost" size={size} disabled={busy} onClick={() => void signIn('google')}>
        <GoogleMark />
        {t.google}
      </Button>
      <Button variant="ghost" size={size} disabled={busy} onClick={() => void signIn('linkedin')}>
        <LinkedInMark />
        {t.linkedin}
      </Button>
      <ErrLine msg={error} />
    </div>
  )
}

/** A strip above content a guest can already see: one line and the ways in. */
export function SignInBanner({ children }: { children: ReactNode }) {
  return (
    <div className="flex flex-col gap-2.5 rounded-card border border-line bg-accent-soft p-3">
      <p className="m-0 text-[13px] leading-snug font-medium text-accent-dark">{children}</p>
      <SignInButtons compact />
    </div>
  )
}

/** What a tab shows a guest when it has nothing to show without an account. */
export function SignInEmpty({ title, lead }: { title: string; lead: string }) {
  return (
    <div className="flex flex-col items-center gap-4 py-6 text-center">
      <Mascot className="size-20" />
      <div className="flex flex-col gap-1.5">
        <h2 className="m-0 text-[17px] font-bold tracking-[-0.015em]">{title}</h2>
        <p className="m-0 text-[13px] leading-relaxed text-muted">{lead}</p>
      </div>
      <div className="w-full max-w-xs">
        <SignInButtons />
      </div>
    </div>
  )
}

function GoogleMark() {
  return (
    <svg viewBox="0 0 18 18" className="size-4" aria-hidden="true">
      <path fill="#4285F4" d="M17.64 9.2c0-.64-.06-1.25-.16-1.84H9v3.48h4.84a4.14 4.14 0 0 1-1.8 2.72v2.26h2.92c1.7-1.57 2.68-3.88 2.68-6.62z" />
      <path fill="#34A853" d="M9 18c2.43 0 4.47-.8 5.96-2.18l-2.92-2.26c-.8.54-1.84.86-3.04.86-2.34 0-4.32-1.58-5.03-3.7H.96v2.33A9 9 0 0 0 9 18z" />
      <path fill="#FBBC05" d="M3.97 10.72A5.4 5.4 0 0 1 3.68 9c0-.6.1-1.18.29-1.72V4.95H.96A9 9 0 0 0 0 9c0 1.45.35 2.83.96 4.05l3.01-2.33z" />
      <path fill="#EA4335" d="M9 3.58c1.32 0 2.5.45 3.44 1.35l2.58-2.58A9 9 0 0 0 9 0 9 9 0 0 0 .96 4.95l3.01 2.33C4.68 5.16 6.66 3.58 9 3.58z" />
    </svg>
  )
}

function LinkedInMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden="true">
      <rect width="24" height="24" rx="4" fill="#0A66C2" />
      <path fill="#fff" d="M7.1 9.6H4.4V19h2.7V9.6zM5.75 5a1.57 1.57 0 1 0 0 3.14 1.57 1.57 0 0 0 0-3.14zM19.6 13.8c0-2.5-1.34-4.4-3.6-4.4a3.1 3.1 0 0 0-2.8 1.5V9.6h-2.6V19h2.7v-5.2c0-1.4.6-2.2 1.7-2.2 1.05 0 1.6.8 1.6 2.2V19h2.8l.2-5.2z" />
    </svg>
  )
}
