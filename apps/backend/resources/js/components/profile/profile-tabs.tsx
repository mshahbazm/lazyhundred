/**
 * The Profile place's tabs. The first four are parts of one profile document, switched in the page without
 * leaving it (one draft, one Save); Answers is its own page. From Answers every tab is a link back to /profile.
 * On a phone the tabs become an accordion: the current one's content opens under its row.
 */
import { Link } from '@inertiajs/react'
import {
  BriefcaseBusinessIcon,
  ChevronDownIcon,
  ClipboardCheckIcon,
  MailIcon,
  MessageSquareTextIcon,
  UserRoundIcon,
} from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useT } from '@/i18n'
import { cn } from '@/lib/cn'
import { pageHref } from '@/lib/me'

export const PROFILE_TABS = ['basics', 'experience', 'application', 'letter'] as const
export type ProfileTab = (typeof PROFILE_TABS)[number]
export type TabKey = ProfileTab | 'answers'

const ICONS: Record<TabKey, ReactNode> = {
  basics: <UserRoundIcon />,
  experience: <BriefcaseBusinessIcon />,
  application: <ClipboardCheckIcon />,
  letter: <MailIcon />,
  answers: <MessageSquareTextIcon />,
}

export const tabFromAddress = (search: string): ProfileTab => {
  const v = new URLSearchParams(search).get('tab')
  return (PROFILE_TABS as readonly string[]).includes(v ?? '') ? (v as ProfileTab) : 'basics'
}

/** The address of a tab: the profile page with its tab, or the answers page. */
export const tabHref = (key: TabKey) =>
  pageHref(key === 'answers' ? '/profile/answers' : key === 'basics' ? '/profile' : `/profile?tab=${key}`)

/** A phone-sized screen. False until the page is in the browser, so the server's page and the first draw agree. */
function useNarrow() {
  const [narrow, setNarrow] = useState(false)
  useEffect(() => {
    const query = window.matchMedia('(max-width: 639px)')
    const sync = () => setNarrow(query.matches)
    sync()
    query.addEventListener('change', sync)
    return () => query.removeEventListener('change', sync)
  }, [])
  return narrow
}

export function ProfileTabs({
  current,
  onSelect,
  children,
}: {
  current: TabKey
  onSelect?: (tab: ProfileTab) => void
  /** The current tab's content: under the strip, or under its row on a phone. */
  children?: ReactNode
}) {
  const t = useT()
  const narrow = useNarrow()
  const labels: Record<TabKey, string> = {
    basics: t.profile.tabBasics,
    experience: t.profile.tabExperience,
    application: t.profile.tabApplication,
    letter: t.profile.tabCoverLetter,
    answers: t.nav.answers,
  }
  const keys: TabKey[] = [...PROFILE_TABS, 'answers']
  const inPage = (key: TabKey) => Boolean(onSelect) && key !== 'answers'

  if (narrow)
    return (
      <div className="-mt-2 divide-y border-y">
        {keys.map((key) => {
          const open = key === current
          const row = (
            <>
              <span className="flex items-center gap-2.5 [&_svg]:size-4">
                {ICONS[key]}
                {labels[key]}
              </span>
              <ChevronDownIcon className={cn('size-4 transition-transform', open && 'rotate-180')} aria-hidden="true" />
            </>
          )
          const rowClass = cn(
            'flex h-12 w-full items-center justify-between text-left font-medium outline-none focus-visible:ring-3 focus-visible:ring-ring/50',
            open ? 'text-brand-strong' : 'text-foreground/80',
          )
          return (
            <div key={key}>
              {open ? (
                <div className={rowClass} aria-current="page">
                  {row}
                </div>
              ) : inPage(key) ? (
                <button type="button" className={rowClass} onClick={() => onSelect!(key as ProfileTab)}>
                  {row}
                </button>
              ) : (
                <Link href={tabHref(key)} className={rowClass}>
                  {row}
                </Link>
              )}
              {open && <div className="pt-2 pb-6">{children}</div>}
            </div>
          )
        })}
      </div>
    )

  return (
    <>
      <Tabs value={current} className="mb-7 max-w-full">
        <TabsList variant="line" className="h-auto w-full justify-start gap-1 rounded-none border-b p-0">
          {keys.map((key) => (
            <TabsTrigger
              key={key}
              value={key}
              className="h-10 flex-none rounded-none px-3.5 group-data-horizontal/tabs:after:bottom-[-1px] data-active:text-brand-strong group-data-[variant=line]/tabs-list:data-active:after:bg-brand"
              nativeButton={inPage(key)}
              {...(inPage(key)
                ? { onClick: () => onSelect!(key as ProfileTab) }
                : { render: <Link href={tabHref(key)} /> })}
            >
              {ICONS[key]}
              {labels[key]}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      {children}
    </>
  )
}
