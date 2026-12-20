// What work you want and where you live: the first thing a guest is asked on
// the Jobs tab, and the Jobs tab's "change what I look for" screen. Saved on the
// profile as jobSearch (a draft until sign-in, then sent up by `flushDraft`).

import { useMemo, useState } from 'react'
import { useStore } from '../hooks'
import { resolveLocale, useContent } from '../../i18n'
import { cn } from '../../lib/cn'
import { countryList, guessCountry } from '../../lib/places'
import * as account from '../../lib/account'
import { WORK_KINDS, type JobSearch, type WorkKind } from '../../lib/types'
import { Button, Input, Label, SearchSelect } from '../ui'
import { StepFrame } from '../wizard/shell'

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
        <SearchSelect
          value={country}
          onChange={setCountry}
          options={countries.map((c) => ({ value: c.code, label: c.name }))}
          placeholder={t.countryPick}
          searchLabel={t.countrySearch}
          emptyLabel={t.countryNone}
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
