import { usePage } from '@inertiajs/react'
import type { Me } from '@/types'

/** The signed-in account. Only for pages behind sign-in, or parts of a public page drawn for the signed in. */
export function useMe(): Me {
  const user = usePage().props.auth?.user
  if (!user) throw new Error('useMe() on a page without a signed-in person')
  return user
}

/** The signed-in account, or null for a guest on a public page (the board, and every place in the sidebar). */
export function useMaybeMe(): Me | null {
  return usePage().props.auth?.user ?? null
}

export function hasProAccess(user: Me | null) {
  return user?.plan === 'pro' || user?.plan === 'ultra'
}

/** The dashboard path the page is on, without the /app base or the query: "/profile"; the board's list is "/jobs". */
export function usePath(): string {
  const address = usePage().url.split(/[?#]/)[0]
  if (address === '/') return '/jobs'
  return address.replace(/^\/app/, '') || '/'
}

/**
 * A page's address from its path in the app (pageHref undoes usePath): "/profile" → "/app/profile". The public
 * job board's list is the site's front door ("/jobs" → "/"); a job and the saved list are under /jobs itself.
 */
export const pageHref = (path: string) =>
  path === '/' ? '/app' : path === '/jobs' ? '/' : path.startsWith('/jobs/') ? path : '/app' + path

/** Sign in (handlers/signin Return), then go to `to`: a local address ("/app/profile"). */
export const signInHref = (to: string) => '/app/return?to=' + encodeURIComponent(to)

/** "Sign in" on a public page: sign in, then come back to this page. */
export function useSignInHref(): string {
  return signInHref(usePage().url)
}
