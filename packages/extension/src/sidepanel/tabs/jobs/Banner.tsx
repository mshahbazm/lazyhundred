// The notice above the job list, the same three states as the dashboard's:
// no profile yet → upload your CV (jobs that fit you come first); a profile on
// the free plan → Early Access is Pro; signed out → sign in (SignInBanner).
// Each can be closed, and stays closed on this device.

import { useEffect, useRef } from 'react'
import { useAccount, useStore } from '../../hooks'
import { usePlan } from '../../live'
import { useContent } from '../../../i18n'
import { failureText } from '../../../i18n/failure'
import * as account from '../../../lib/account'
import { APP_URL } from '../../../lib/api'
import { profileStarted } from '../../../lib/types'
import * as store from '../../../lib/store'
import { Button, IconButton } from '../../ui'
import { CvReading } from '../../wizards/cv'
import { startWithCv, useStartWithCv } from '../../wizards/startWithCv'
import { SignInBanner } from '../../SignIn'
import { Mascot } from '../../Mascot'

export function JobsBanner({ guest }: { guest: boolean }) {
  const t = useContent('jobs')
  const guestText = useContent('start').guest
  const [settings, , loaded] = useStore('settings')
  const [profile, , profileLoaded] = useAccount('profile')
  const [resumes] = useAccount('resumes')
  const { plan } = usePlan()
  const run = useStartWithCv()
  const file = useRef<HTMLInputElement>(null)
  const home = useContent('home')
  const upgrade = useContent('settings').upgrade

  useEffect(() => {
    if (guest) return
    void account.followReadings().catch((e) => console.warn('[shortlisted] CV reading:', e))
  }, [guest])

  if (guest) return <SignInBanner>{guestText.jobsBanner}</SignInBanner>
  if (!loaded || !profileLoaded) return null

  const dismissed = settings.dismissed ?? []
  const close = (key: string) => (
    <IconButton
      icon="close"
      aria-label={t.closeBanner}
      className="absolute top-1.5 right-1.5"
      onClick={() => void store.update('settings', (cur) => ({ ...cur, dismissed: [...(cur.dismissed ?? []), key] }))}
    />
  )
  const frame = 'relative flex flex-col gap-2 rounded-card border border-accent/20 bg-accent-soft p-3 pr-9'

  if (!profileStarted(profile)) {
    if (dismissed.includes('match')) return null
    const waiting = resumes.find((r) => r.source === 'uploaded' && (r.status === 'pending' || r.status === 'learning'))
    const status = run.status ?? waiting?.status
    return (
      <section className={frame}>
        {close('match')}
        <div className="flex items-center gap-2.5">
          <Mascot className="size-8 shrink-0" />
          <h2 className="m-0 text-[14px] leading-snug font-semibold">{t.matchTitle}</h2>
        </div>
        <p className="m-0 text-[13px] leading-snug text-muted">{run.busy ? home.startReading : t.matchHint}</p>
        <div>
          <Button size="sm" disabled={run.busy} onClick={() => file.current?.click()}>
            {run.busy ? home.startReadingButton : home.startCta}
          </Button>
        </div>
        {!run.busy && <CvReading status={status} className="text-[12.5px]" />}
        {run.error != null && <p className="m-0 text-[13px] text-bad">{failureText(home, run.error)}</p>}
        {run.empty && <p className="m-0 text-[13px] text-muted">{home.startEmpty}</p>}
        <input
          ref={file}
          type="file"
          accept="application/pdf"
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0]
            if (f) void startWithCv(f)
            e.target.value = ''
          }}
        />
      </section>
    )
  }

  const days = plan ? plan.limits.jobDelayHours / 24 : 0
  if (days > 0 && !dismissed.includes('early')) {
    return (
      <section className={frame}>
        {close('early')}
        <h2 className="m-0 text-[14px] leading-snug font-semibold">{t.earlyTitle}</h2>
        <p className="m-0 text-[13px] leading-snug text-muted">{t.earlyBody(days)}</p>
        <div>
          <Button size="sm" onClick={() => void chrome.tabs.create({ url: APP_URL + '/app/pro' })}>
            {upgrade}
          </Button>
        </div>
      </section>
    )
  }
  return null
}
