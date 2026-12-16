// First run: what work you want and where you live, then sign in, then the
// job list. Nothing else is asked up front: the CV comes the first time you
// apply, which is when filling a form needs it.
//
//   work   → kinds of work + country (saved on the profile as jobSearch)
//   signin → Continue with Google, or Continue with LinkedIn (the only ways in)
//
// A signed-out person who already chose their work (signed out later) starts
// at `signin`.

import { useMemo, useState } from 'react'
import { useStore, useAccount } from '../hooks'
import { resolveLocale, useContent } from '../../i18n'
import { cn } from '../../lib/cn'
import { countryList, guessCountry } from '../../lib/places'
import * as api from '../../lib/api'
import * as account from '../../lib/account'
import { sendMsg } from '../../lib/messaging'
import { WORK_KINDS, type JobSearch, type WorkKind } from '../../lib/types'
import { Button, Input, Label, Select } from '../ui'
import { ErrLine, StepFrame, WizardShell } from '../wizard/shell'

type Step = 'work' | 'signin'

export function StartFlow() {
  const t = useContent('start')
  const [profile] = useAccount('profile')
  const saved = profile.jobSearch
  const hasSearch = Boolean(saved && (saved.categories.length || saved.role) && saved.country)
  const [step, setStep] = useState<Step>(hasSearch ? 'signin' : 'work')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const failure = (e: unknown) => {
    const code = e instanceof api.ApiFailure ? e.code : 'other'
    setError((t.errors as Record<string, string>)[code] ?? t.errors.other)
  }
  const run = async (task: () => Promise<void>) => {
    setBusy(true)
    setError('')
    try {
      await task()
    } catch (e) {
      failure(e)
    } finally {
      setBusy(false)
    }
  }
  const back = step === 'signin' && !hasSearch ? () => setStep('work') : null

  return (
    <WizardShell canBack={Boolean(back)} disabled={busy} onBack={() => back?.()} backLabel={t.back}>
      {step === 'work' && <WorkStep initial={saved} onNext={() => setStep('signin')} />}

      {step === 'signin' && (
        <StepFrame title={t.signinTitle} lead={t.signinLead}>
          <div className="flex flex-col gap-2.5">
            <Button variant="ghost" size="lg" disabled={busy} onClick={() => signIn('google')}>
              <GoogleMark />
              {t.google}
            </Button>
            <Button variant="ghost" size="lg" disabled={busy} onClick={() => signIn('linkedin')}>
              <LinkedInMark />
              {t.linkedin}
            </Button>
            <ErrLine msg={error} />
          </div>
        </StepFrame>
      )}
    </WizardShell>
  )

  function signIn(provider: api.SignInProvider) {
    void run(async () => {
      const reply = await sendMsg<{ userId?: string; error?: { api?: api.FailureCode } }>({ type: 'signIn', provider })
      if (!reply?.userId) throw new api.ApiFailure(reply?.error?.api ?? 'INTERNAL')
    })
  }
}

/** Kinds of work + country. Also the Jobs tab's "change what I look for" screen. */
export function WorkStep({ initial, onNext }: { initial?: JobSearch; onNext: () => void }) {
  const t = useContent('start')
  const [settings] = useStore('settings')
  const locale = resolveLocale(settings.locale)
  const countries = useMemo(() => countryList(locale), [locale])
  const [kinds, setKinds] = useState<WorkKind[]>(initial?.categories ?? [])
  const [other, setOther] = useState(Boolean(initial?.role))
  const [role, setRole] = useState(initial?.role ?? '')
  const [country, setCountry] = useState(initial?.country ?? guessCountry() ?? '')

  const toggle = (k: WorkKind) => setKinds((v) => (v.includes(k) ? v.filter((x) => x !== k) : [...v, k]))
  const ready = (kinds.length > 0 || (other && role.trim().length > 1)) && Boolean(country)

  const next = async () => {
    const jobSearch: JobSearch = { categories: kinds, role: other ? role.trim() || undefined : undefined, country }
    await account.update('profile', (p) => ({ ...p, jobSearch }))
    onNext()
  }

  return (
    <StepFrame title={t.workTitle} lead={t.workLead}>
      <div className="flex flex-col gap-1.5">
        {WORK_KINDS.map((k) => (
          <Option key={k} on={kinds.includes(k)} label={t.kinds[k].label} hint={t.kinds[k].hint} onClick={() => toggle(k)} />
        ))}
        <Option on={other} label={t.somethingElse} hint={t.somethingElseHint} onClick={() => setOther((v) => !v)} />
        {other && (
          <Input autoFocus maxLength={200} value={role} placeholder={t.rolePlaceholder} onChange={(e) => setRole(e.target.value)} />
        )}
      </div>
      <div className="mt-5 flex flex-col gap-1.5">
        <Label>{t.countryLabel}</Label>
        <Select
          value={country}
          onChange={setCountry}
          options={[{ value: '', label: t.countryPick }, ...countries.map((c) => ({ value: c.code, label: c.name }))]}
        />
        <p className="m-0 text-[11.5px] leading-[1.45] text-faint">{t.countryHint}</p>
      </div>
      <Button size="lg" className="mt-5" disabled={!ready} onClick={() => void next()}>{t.showJobs}</Button>
    </StepFrame>
  )
}

/** One row of the "kind of work" list: a checkbox you can tap anywhere on.
 *  The name sits above its examples so every row keeps one shape in a narrow panel. */
function Option({ on, label, hint, onClick }: { on: boolean; label: string; hint: string; onClick: () => void }) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={on}
      onClick={onClick}
      className={cn(
        'flex w-full cursor-pointer items-start gap-2.5 rounded-card border px-3 py-2.5 text-left transition-colors',
        on ? 'border-accent bg-accent-soft' : 'border-line bg-bg hover:bg-hover',
      )}
    >
      <span
        className={cn(
          'mt-0.5 grid size-4 flex-none place-items-center rounded-[4px] border-[1.5px] text-[10px] leading-none text-white',
          on ? 'border-accent bg-accent' : 'border-faint',
        )}
      >
        {on ? '✓' : ''}
      </span>
      <span className="flex min-w-0 flex-col gap-0.5">
        <span className="text-[13.5px] leading-tight font-semibold">{label}</span>
        <span className="text-[11.5px] leading-snug text-muted">{hint}</span>
      </span>
    </button>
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
