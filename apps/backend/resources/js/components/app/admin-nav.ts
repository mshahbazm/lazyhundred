// The admin area's places, in sidebar order: a group of their own under the person's places
// (nav.ts), shown only to staff (`me.isAdmin`). The shell draws them and their breadcrumbs.
import {
  BriefcaseBusinessIcon,
  Building2Icon,
  GaugeIcon,
  KeyRoundIcon,
  ScrollTextIcon,
  UsersIcon,
  type LucideIcon,
} from 'lucide-react'
import type { Messages } from '@/i18n'

export type AdminNavItem = { to: string; label: Exclude<keyof Messages['admin']['nav'], 'section'>; icon: LucideIcon }

export const ADMIN_NAV = [
  { to: '/admin', label: 'overview', icon: GaugeIcon },
  { to: '/admin/companies', label: 'companies', icon: Building2Icon },
  { to: '/admin/jobs', label: 'jobs', icon: BriefcaseBusinessIcon },
  { to: '/admin/users', label: 'users', icon: UsersIcon },
  { to: '/admin/data-keys', label: 'dataKeys', icon: KeyRoundIcon },
  { to: '/admin/log', label: 'log', icon: ScrollTextIcon },
] as const satisfies readonly AdminNavItem[]

/** The admin place a path (without the /app base) is in; null outside the admin area. */
export function adminNavItemFor(path: string): (typeof ADMIN_NAV)[number] | null {
  if (path !== '/admin' && !path.startsWith('/admin/')) return null
  return (
    ADMIN_NAV.find((item) => item.to !== '/admin' && (path === item.to || path.startsWith(item.to + '/'))) ??
    ADMIN_NAV[0]
  )
}
