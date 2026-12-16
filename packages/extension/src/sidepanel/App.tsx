import { useEffect, useState } from 'react'
import { useStore, useAccount } from './hooks'
import { useQueue } from './live'
import { useContent } from '../i18n'
import { StartFlow } from './wizards/start'
import { ProfileWizard } from './wizards/profile'
import { JobsTab } from './tabs/JobsTab'
import { ApplyTab } from './tabs/ApplyTab'
import { ProfileTab } from './tabs/ProfileTab'
import { ResumesTab } from './tabs/ResumesTab'
import { SettingsTab } from './tabs/SettingsTab'
import { TabIcon } from './ui'
import { cn } from '../lib/cn'
import { Toasts } from './toast'
import * as store from '../lib/store'
import { sendMsg } from '../lib/messaging'
import { resumeHelpWanted } from '../lib/types'

// Jobs is the starting point. Apply also handles forms open in this tab.
const TABS = ['jobs', 'apply', 'profile', 'cvs', 'settings'] as const
type Tab = (typeof TABS)[number]

export function App() {
  const [auth, , loaded] = useStore('auth')
  const [checked, setChecked] = useState(false)
  useEffect(() => {
    const check = () => sendMsg({ type: 'syncSession' }).catch(() => undefined)
    void check().then(() => setChecked(true))
    window.addEventListener('online', check)
    window.addEventListener('focus', check)
    return () => {
      window.removeEventListener('online', check)
      window.removeEventListener('focus', check)
    }
  }, [])
  if (!loaded || !checked) return null
  // Remount all account hooks, editors and navigation on an account change.
  return auth ? <Panel key={auth.userId} /> : <StartFlow />
}

function Panel() {
  const [tab, setTab] = useState<Tab>('jobs')
  const t = useContent('nav')
  const settingsTitle = useContent('settings').title

  // Navigation hints from outside the panel ("Update profile" on the fit
  // report): consume once, then clear.
  useEffect(() => {
    const consume = (nav: string) => {
      if (nav !== 'profile') return
      setTab('profile')
      void store.set('pendingNav', '')
    }
    void store.get('pendingNav').then(consume)
    return store.onChange('pendingNav', consume)
  }, [])

  // ---------- routing ----------
  // Signed out → the first run (what work, where you live, sign in). Signed in
  // → the app, starting on Jobs. The profile wizard is not a route: it opens on
  // demand ("fill it in by hand", or the Profile tab while the account still
  // asks for help with its profile, below), and stays until it calls onDone.
  const [profile, , profileLoaded] = useAccount('profile')
  const needsProfile = resumeHelpWanted(profile)
  const [activeWizard, setActiveWizard] = useState<null | 'door' | 'review'>(null)

  // The wizard ends on the profile it made, where the rest is added.
  const closeWizard = () => {
    setActiveWizard(null)
    setTab('profile')
  }

  if (!profileLoaded) return null
  if (activeWizard) return <ProfileWizard entry={activeWizard} onDone={closeWizard} />

  // The other way into a profile besides uploading a CV: the wizard's basics.
  const fillByHand = () => setActiveWizard('review')

  const label: Record<Tab, string> = { settings: settingsTitle, jobs: t.jobs, apply: t.apply, profile: t.profile, cvs: t.cvs }

  return (
    <>
      <div className="flex min-h-0 flex-1 flex-col">
        {tab === 'jobs' && <JobsTab onGoProfile={() => setTab('profile')} />}
        {tab === 'apply' && <ApplyTab onGoProfile={() => setTab('profile')} onBrowseJobs={() => setTab('jobs')} />}
        {tab === 'profile' && <ProfileTab />}
        {tab === 'settings' && <SettingsTab />}
        {tab === 'cvs' && (
          <ResumesTab
            onGoProfile={() => setTab('profile')}
            onFillByHand={fillByHand}
          />
        )}
      </div>
      <nav className="grid flex-none grid-cols-5 gap-0.5 border-t border-line bg-band p-1.5">
        {TABS.map((name) => (
          <button
            key={name}
            className={cn(
              'relative flex cursor-pointer flex-col items-center gap-1 rounded-field px-0.5 py-2',
              'min-w-0 text-[11px] font-medium transition-colors min-[390px]:text-xs',
              name === tab ? 'bg-bg text-nav shadow-sm ring-1 ring-line [&>svg]:text-accent' : 'text-nav hover:bg-bg/60 [&>svg]:text-muted',
            )}
            aria-current={name === tab ? 'page' : undefined}
            onClick={() => {
              // This account asked for help with its profile: the tap opens
              // the wizard instead of the (still-empty) profile page.
              if (name === 'profile' && needsProfile) {
                setActiveWizard('door')
                return
              }
              setTab(name)
            }}
          >
            <TabIcon name={name} />
            <span className="max-w-full truncate">{label[name]}</span>
            {name === 'apply' && <ReadyBadge />}
          </button>
        ))}
      </nav>
      <Toasts />
    </>
  )
}

/**
 * How many prepared applications are ready to send, on the Apply tab. Only
 * rendered signed in; the shared queue is forgotten on sign-out, so the next
 * account starts from nothing.
 */
function ReadyBadge() {
  const { items } = useQueue()
  const count = items?.filter((i) => i.status === 'ready').length ?? 0
  if (!count) return null
  return (
    <span className="absolute top-1 left-[calc(50%+6px)] min-w-4 rounded-full bg-accent px-1 text-[9.5px] leading-4 font-bold text-white tabular-nums">
      {count}
    </span>
  )
}
