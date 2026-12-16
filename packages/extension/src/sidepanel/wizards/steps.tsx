// Steps of the profile wizard (wizards/profile.tsx). A step is data, so a
// wizard references it rather than copying it.

import { useContent } from '../../i18n'
import { Button, Input, Label, ToggleChips } from '../ui'
import { StepFrame, Actions, type BaseCtx, type Step } from '../wizard'
import { useAccount } from '../hooks'
import { SalaryCurrency, payCurrency } from '../components'
import { Profile } from '../../lib/types'

export type OnbContent = ReturnType<typeof useContent<'onboarding'>>

// The job types offered on the "quick basics" step: a STABLE key (what we store,
// comma-joined) plus its i18n label key (what we show). Storing the stable key —
// not the localized label — means the selection survives a language switch.
const JOB_TYPES = [
  { value: 'full_time', key: 'jobTypeFullTime' },
  { value: 'part_time', key: 'jobTypePartTime' },
  { value: 'contract', key: 'jobTypeContract' },
  { value: 'internship', key: 'jobTypeInternship' },
  { value: 'freelance', key: 'jobTypeFreelance' },
  { value: 'any', key: 'jobTypeOpenToAny' },
] as const

/** The context the profile wizard provides: the i18n bundle and a `finish`
 *  that ends the wizard (the App router then decides where the user lands). */
export interface WizCtx extends BaseCtx {
  t: OnbContent
  finish: () => void
}

/** "Does this look right?" once our backend has read an uploaded CV into the
 *  profile; the basics, by hand, when it holds nothing yet. Reads/writes the
 *  identity in the account directly (like answersStep), so it needs nothing
 *  from the wizard's ctx beyond `t`. Advances to `next` via the button.
 *  Generic in wizard state. */
export function reviewStep<S>(next: string): Step<S, WizCtx> {
  return {
    next,
    view: ({ api, ctx }) => {
      const [profile, saveProfile] = useAccount('profile')
      const t = ctx.t
      const setIdentity = (k: keyof Profile['identity'], v: string) =>
        saveProfile({ ...profile, identity: { ...profile.identity, [k]: v } })
      const setLink = (k: keyof Profile['links'], v: string) =>
        saveProfile({ ...profile, links: { ...profile.links, [k]: v } })
      // A resume without a name is not useful; everything else stays optional.
      const nameOk = profile.identity.firstName.trim().length > 0
      // Nothing read from a CV: these are the basics, filled by hand.
      const byHand = !profile.work.length && !profile.skills.length
      return (
        <StepFrame
          title={byHand ? t.basicsTitle : t.reviewTitle}
          lead={byHand ? t.basicsLead : t.reviewLead(profile.work.length, profile.skills.length)}
        >
          <div className="flex flex-col gap-4">
            <div className="flex gap-2.5 [&>*]:flex-1">
              <Label>{t.firstName}
                <Input type="text" value={profile.identity.firstName} onChange={(e) => setIdentity('firstName', e.target.value)} /></Label>
              <Label>{t.lastName}
                <Input type="text" value={profile.identity.lastName} onChange={(e) => setIdentity('lastName', e.target.value)} /></Label>
            </div>
            <Label>{t.email}
              <Input type="text" value={profile.identity.email} onChange={(e) => setIdentity('email', e.target.value)} /></Label>
            <div className="flex gap-2.5 [&>*]:flex-1">
              <Label>{t.phone}
                <Input type="text" value={profile.identity.phone} onChange={(e) => setIdentity('phone', e.target.value)} /></Label>
              <Label>{t.location}
                <Input type="text" value={profile.identity.location} onChange={(e) => setIdentity('location', e.target.value)} /></Label>
            </div>
            <div className="flex flex-col gap-2.5">
              <Label>{t.linkedin}
                <Input type="text" placeholder={t.linkedinPlaceholder} value={profile.links.linkedin ?? ''} onChange={(e) => setLink('linkedin', e.target.value)} /></Label>
              <Label>{t.github}
                <Input type="text" placeholder={t.githubPlaceholder} value={profile.links.github ?? ''} onChange={(e) => setLink('github', e.target.value)} /></Label>
              <Label>{t.portfolio}
                <Input type="text" placeholder={t.portfolioPlaceholder} value={profile.links.portfolio ?? ''} onChange={(e) => setLink('portfolio', e.target.value)} /></Label>
            </div>
          </div>
          <Actions>
            <Button disabled={!nameOk} onClick={() => api.next()}>{t.looksRight}</Button>
          </Actions>
        </StepFrame>
      )
    },
  }
}

/** The answer-bank seed: the final step of both paths (a CV, or by hand). Reads and writes the persisted profile facts directly and
 *  ends the wizard via `finish`. Generic in the wizard's state (it uses none). */
export function answersStep<S>(): Step<S, WizCtx> {
  return {
    view: ({ ctx }) => {
      const [profile, saveProfile] = useAccount('profile')
      const t = ctx.t
      const setFact = (k: keyof Profile['facts'], v: string | number | undefined) =>
        saveProfile({ ...profile, facts: { ...profile.facts, [k]: v } })
      // Numeric facts: empty clears to undefined; anything non-numeric is ignored.
      const setNum = (k: keyof Profile['facts'], raw: string) => {
        const n = raw === '' ? undefined : Number(raw)
        const currency = k !== 'noticeDays' && n != null ? payCurrency(profile) : undefined
        saveProfile({
          ...profile,
          facts: { ...profile.facts, ...(currency && { salaryCurrency: currency }), [k]: n === undefined || Number.isNaN(n) ? undefined : n },
        })
      }
      const jobTypeOptions = JOB_TYPES.map((j) => ({ value: j.value, label: t[j.key] }))
      const jobTypes = (profile.facts.jobType ?? '').split(',').map((s) => s.trim()).filter(Boolean)
      return (
        <StepFrame title={t.answersTitle} lead={t.answersLead}>
          <div className="flex flex-col gap-4">
            <div className="flex flex-col gap-[5px]">
              <span className="text-[11.5px] font-semibold text-muted">{t.jobTypeLabel}</span>
              <ToggleChips values={jobTypes} options={jobTypeOptions} onChange={(next) => setFact('jobType', next.join(', '))} />
            </div>
            <SalaryCurrency profile={profile} onChange={(v) => setFact('salaryCurrency', v)} />
            <div className="flex gap-2.5 [&>*]:flex-1">
              <Label>{t.salaryHourlyLabel}
                <Input type="number" inputMode="numeric" min={0} placeholder={t.salaryHourlyPlaceholder}
                  value={profile.facts.salaryHourly ?? ''} onChange={(e) => setNum('salaryHourly', e.target.value)} /></Label>
              <Label>{t.salaryMonthlyLabel}
                <Input type="number" inputMode="numeric" min={0} placeholder={t.salaryMonthlyPlaceholder}
                  value={profile.facts.salaryMonthly ?? ''} onChange={(e) => setNum('salaryMonthly', e.target.value)} /></Label>
            </div>
            <Label>{t.noticeDaysLabel}
              <Input type="number" inputMode="numeric" min={0} placeholder={t.noticeDaysHint}
                value={profile.facts.noticeDays ?? ''} onChange={(e) => setNum('noticeDays', e.target.value)} /></Label>
          </div>
          <Actions>
            <Button onClick={ctx.finish}>{t.continue}</Button>
            <Button variant="link" onClick={ctx.finish}>{t.skip}</Button>
          </Actions>
        </StepFrame>
      )
    },
  }
}
