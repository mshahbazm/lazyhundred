import { useState } from 'react'
import { useStore } from '../hooks'
import { Body, Button, Checkbox, Lede, Row, ScreenHead, Select, TopBar, useStack } from '../ui'
import { LOCALES, LOCALE_LABELS, isLocale, useContent } from '../../i18n'
import { APP_URL } from '../../lib/api'
import { usePlan } from '../live'
import { ArrowUpRight } from 'lucide-react'
import * as store from '../../lib/store'
import { SignInEmpty } from '../SignIn'
import { sendMsg } from '../../lib/messaging'

export function SettingsTab() {
  const t = useContent('settings')
  const jobs = useContent('jobs')
  const { plan } = usePlan()
  const tacc = useContent('account')
  const guest = useContent('start').guest
  const [auth] = useStore('auth')
  const [signingOut, setSigningOut] = useState(false)
  const nav = useStack()
  const [settings] = useStore('settings')
  const go = (screen: string) => nav.push(screen)
  const s = settings
  // Merge against LIVE storage (read-modify-write), never a blind full object
  // from React state: a stale copy here would otherwise clobber a field written
  // elsewhere while this screen is open.
  const set = (patch: Partial<typeof s>) => void store.update('settings', (cur) => ({ ...cur, ...patch }))


  if (nav.screen === 'account' && !auth) {
    return (
      <Screen title={tacc.title} onBack={nav.back} t={t}>
        <SignInEmpty title={guest.account.title} lead={guest.account.lead} />
      </Screen>
    )
  }

  if (nav.screen === 'account') {
    return (
      <Screen title={tacc.title} onBack={nav.back} t={t}>
        <p className="m-0 text-[14px] font-semibold">{auth ? tacc.signedInAs(auth.email) : ''}</p>
        <Lede>{tacc.signOutHint}</Lede>
        <Button
          variant="ghost"
          disabled={signingOut}
          onClick={() => {
            setSigningOut(true)
            // Clearing the session flips the panel back to the first run.
            void sendMsg({ type: 'signOut' }).finally(() => setSigningOut(false))
          }}
        >
          {signingOut ? tacc.signingOut : tacc.signOut}
        </Button>
      </Screen>
    )
  }

  if (nav.screen === 'language') {
    return (
      <Screen title={t.languageTitle} onBack={nav.back} t={t}>
        <Select
          value={isLocale(s.locale) ? s.locale : 'auto'}
          onChange={(v) => set({ locale: v === 'auto' ? undefined : v })}
          options={[
            { value: 'auto', label: t.languageAuto },
            ...LOCALES.map((code) => ({ value: code, label: LOCALE_LABELS[code] })),
          ]}
        />
      </Screen>
    )
  }

  if (nav.screen === 'detect') {
    return (
      <Screen title={t.whereILook} onBack={nav.back} t={t}>
        <Lede>{t.detectHint}</Lede>
        <Checkbox
          label={t.detectToggle}
          checked={s.detectEverywhere !== false}
          onChange={(e) => set({ detectEverywhere: e.target.checked })}
        />
      </Screen>
    )
  }

  return (
    <>
      <TopBar title={t.title} />
      <Body screen={nav.screen}>
        {plan && (
          <section className="shrink-0 overflow-hidden rounded-2xl border border-line bg-bg">
            <div className="flex items-center justify-between gap-2 border-b border-line bg-hover/60 px-4 py-3">
              <h2 className="text-base font-semibold tracking-tight">
                {t[plan.plan]}
                {plan.interval && <span className="ml-2 text-xs font-medium text-muted">{t[plan.interval]}</span>}
              </h2>
              <Button size="sm" variant={plan.plan === 'free' ? 'primary' : 'ghost'}
                onClick={() => void chrome.tabs.create({ url: APP_URL + (plan.plan === 'free' ? '/app/pro' : '/app/settings') })}>
                {plan.plan === 'free' ? t.upgrade : t.planTitle}<ArrowUpRight aria-hidden size={15} />
              </Button>
            </div>
            <div className="border-b border-line px-4 py-3 text-sm">
              <p className="m-0 font-semibold">{jobs.earlyAccess}</p>
              {plan.limits.jobDelayHours > 0 && <p className="mt-1 mb-0 text-muted">{jobs.earlyBody(plan.limits.jobDelayHours / 24)}</p>}
            </div>
            <dl className="divide-y divide-line px-4">
              {[[t.cvs, plan.limits.dailyCvs], [t.letters, plan.limits.dailyLetters], [t.fits, plan.limits.dailyFits],
                [t.forms, plan.limits.dailyPageAnswers], [t.queue, plan.limits.dailyQueue],
                ...(plan.limits.monthlyAutoApplies ? [[t.autoApply, plan.limits.monthlyAutoApplies]] : [])].map(([label, count]) => (
                <div key={label} className="flex items-center justify-between gap-3 py-3">
                  <dt className="text-muted">{label}</dt><dd className="font-semibold tabular-nums">{count === 0 ? <span className="rounded-md bg-accent-soft px-1.5 py-0.5 text-xs text-accent-dark">{t.pro}</span> : count}</dd>
                </div>
              ))}
            </dl>
          </section>
        )}

        <div className="shrink-0 overflow-hidden rounded-card border border-line bg-bg">
          <Row title={tacc.title} sub={auth?.email} onClick={() => go('account')} />
          {plan?.limits.mcp && <Row title={t.mcp} right={<ArrowUpRight aria-hidden size={16} />} onClick={() => void chrome.tabs.create({ url: APP_URL + '/app/mcp' })} />}
          <Row
            title={t.languageTitle}
            sub={isLocale(s.locale) ? LOCALE_LABELS[s.locale] : t.languageAuto}
            onClick={() => go('language')}
          />
          <Row
            title={t.whereILook}
            sub={s.detectEverywhere === false ? t.detectOff : t.detectOn}
            onClick={() => go('detect')}
          />
        </div>
      </Body>
    </>
  )
}

function Screen({
  title,
  onBack,
  t,
  children,
}: {
  title: string
  onBack: () => void
  t: ReturnType<typeof useContent<'settings'>>
  children: React.ReactNode
}) {
  return (
    <>
      <ScreenHead title={title} onBack={onBack} backLabel={t.back} />
      <Body screen={title}>{children}</Body>
    </>
  )
}
