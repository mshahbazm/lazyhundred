import { useEffect, useState } from 'react'
import { useStore, useAccount } from './hooks'
import { useContent } from '../i18n'
import { SignInEmpty } from './SignIn'
import { ProfileWizard } from './wizards/profile'
import { JobsTab } from './tabs/JobsTab'
import { ProfileTab } from './tabs/ProfileTab'
import { ResumesTab } from './tabs/ResumesTab'
import { SettingsTab } from './tabs/SettingsTab'
import { Body, TabIcon, TopBar } from './ui'
import { cn } from '../lib/cn'
import { Toasts } from './toast'
import * as store from '../lib/store'
import { sendMsg } from '../lib/messaging'
import { resumeHelpWanted } from '../lib/types'

// Jobs is the starting point. Apply also handles forms open in this tab.
const TABS = ['jobs', 'profile', 'cvs', 'settings'] as const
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
  // Signed out is the same panel: Jobs opens to everyone, the rest ask you to sign in.
  return <Panel key={auth?.userId ?? 'guest'} guest={!auth} />
}

function Panel({ guest }: { guest: boolean }) {
  const [tab, setTab] = useState<Tab>('jobs')
  const t = useContent('nav')
  const settingsTitle = useContent('settings').title
  const g = useContent('start').guest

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
  // Everyone starts on Jobs. A guest is asked what work and where they live
  // there, can browse, and meets a sign-in prompt on whatever needs an account.
  // The profile wizard is not a route: it opens on
  // demand ("fill it in by hand", or the Profile tab while the account still
  // asks for help with its profile, below), and stays until it calls onDone.
  const [profile, , profileLoaded] = useAccount('profile')
  const needsProfile = !guest && resumeHelpWanted(profile)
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

  const label: Record<Tab, string> = { settings: settingsTitle, jobs: t.jobs, profile: t.profile, cvs: t.cvs }

  return (
    <>
      <div className="flex min-h-0 flex-1 flex-col">
        {tab === 'jobs' && <JobsTab guest={guest} onGoProfile={() => setTab('profile')} />}
        {guest && (tab === 'profile' || tab === 'cvs') && (
          <GuestTab heading={label[tab]} {...g[tab]} />
        )}
        {!guest && tab === 'profile' && <ProfileTab />}
        {tab === 'settings' && <SettingsTab />}
        {!guest && tab === 'cvs' && (
          <ResumesTab
            onGoProfile={() => setTab('profile')}
            onFillByHand={fillByHand}
          />
        )}
      </div>
      <nav className="grid flex-none grid-cols-4 gap-0.5 border-t border-line bg-band p-1.5">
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
          </button>
        ))}
      </nav>
      <Toasts />
    </>
  )
}

/** A tab that needs an account, as a guest sees it: what it is for, and the way in. */
function GuestTab({ heading, title, lead }: { heading: string; title: string; lead: string }) {
  return (
    <>
      <TopBar title={heading} />
      <Body center screen="guest">
        <SignInEmpty title={title} lead={lead} />
      </Body>
    </>
  )
}
