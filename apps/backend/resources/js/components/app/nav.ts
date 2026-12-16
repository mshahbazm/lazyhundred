// The places in the dashboard, in sidebar order. The shell draws the sidebar and the breadcrumbs from
// this list, for guests too: every place opens for a guest, as it is or (a page of the person's own data) as
// its empty state with Sign in. Answers are part of Profile (/profile/answers), not a place of their own.
import {
  BriefcaseIcon,
  FileTextIcon,
  HeartIcon,
  InfoIcon,
  PlugIcon,
  SendIcon,
  SettingsIcon,
  UserRoundIcon,
  type LucideIcon,
} from 'lucide-react'
import type { Messages } from '@/i18n'

export type NavItem = { to: string; label: keyof Messages['nav']; icon: LucideIcon }

export const NAV = [
  { to: '/jobs', label: 'jobs', icon: BriefcaseIcon },
  { to: '/applications', label: 'applications', icon: SendIcon },
  { to: '/profile', label: 'profile', icon: UserRoundIcon },
  { to: '/cvs', label: 'cvs', icon: FileTextIcon },
  { to: '/mcp', label: 'mcp', icon: PlugIcon },
  { to: '/pro', label: 'support', icon: HeartIcon },
] as const satisfies readonly NavItem[]

export const SETTINGS = { to: '/settings', label: 'settings', icon: SettingsIcon } as const satisfies NavItem

/** The nav item a path (without the /app base) belongs to. Jobs is the home, so it is also the answer for anything else. */
export function navItemFor(path: string): NavItem {
  if (path === SETTINGS.to) return SETTINGS
  if (path === '/about') return { to: '/about', label: 'howItWorks', icon: InfoIcon }
  return NAV.find((item) => path === item.to || path.startsWith(item.to + '/')) ?? NAV[0]
}
