// The worker owns session changes. A dashboard tab can ask us to check the
// server, never supply an identity or receive a credential.
import { endAccountRun, prepareAccountRun } from './batch'
import * as account from '../lib/account'
import * as api from '../lib/api'
import * as store from '../lib/store'
import type { Msg } from '../lib/messaging'
import type { AuthState } from '../lib/types'

type SessionRequest = Extract<Msg, { type: 'syncSession' | 'signIn' | 'signOut' }>

// Opening a panel, navigating and finishing OAuth can overlap. Never apply
// the response from an earlier check after a later sign-out.
let chain: Promise<unknown> = Promise.resolve()
let queuedCheck: Promise<{ userId: string | null }> | undefined

export function sessionRequest(msg: SessionRequest) {
  // A burst of tabs may all request the same check. Once it starts, a
  // new notification needs a fresh check (the cookie may have changed).
  if (msg.type === 'syncSession' && queuedCheck) return queuedCheck
  const run = chain.then(() => {
    if (queuedCheck === run) queuedCheck = undefined
    return reconcile(msg)
  })
  queuedCheck = msg.type === 'syncSession' ? run : undefined
  chain = run.catch(() => undefined)
  return run
}

async function reconcile(msg: SessionRequest) {
  const current = await store.get('auth')
  if (msg.type === 'signOut' && current) {
    await store.set('pendingSignOut', current.token)
    await forget(current.userId)
  }

  // When offline, sign out locally immediately. Retry revocation before
  // accepting a dashboard session, so it cannot silently log us back in.
  const pending = await store.get('pendingSignOut')
  if (pending) {
    await api.browserSession(pending, 'sign-out')
    await store.set('pendingSignOut', null)
  }
  if (msg.type === 'signOut') return { userId: null }

  const session = msg.type === 'signIn'
    ? await api.signInWith(msg.provider)
    : await api.browserSession(current?.token, 'sync')
  // Never persist entitlement information with the device's token.
  const next = session && { token: session.token, userId: session.userId, name: session.name, email: session.email }
  await apply(current, next, msg.type === 'signIn')
  await store.setSession('overlayPro', session?.access?.plan === 'pro' || session?.access?.plan === 'ultra'
    ? { userId: session.userId, expiresAt: session.access.expiresAt } : null)
  return { userId: next?.userId ?? null }
}

async function forget(userId: string) {
  await store.set('auth', null)
  await Promise.all([account.clear(), store.clearSession(), endAccountRun(userId)])
}

async function apply(current: AuthState | null, next: AuthState | null, interactive: boolean) {
  if (current?.token === next?.token) return
  if (current && current.userId !== next?.userId) await forget(current.userId)
  if (!next) return
  // Only an explicit sign-in should send a guest's draft to an account.
  if (!interactive && !current) await account.clear()
  if (next.userId !== current?.userId) await prepareAccountRun(next.userId)
  await store.set('auth', next)
  if (interactive && !current) {
    await account.flushDraft().catch((e) => console.warn('[LazyHundred] first-run answers:', e))
  }
  await store.update('settings', (s) => ({ ...s, onboarded: true }))
}

export function syncSession() {
  void sessionRequest({ type: 'syncSession' }).catch(() => undefined)
}
