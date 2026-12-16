// What the server gives every page (bootstrap/app.go `share`, and handlers/me for Me).
import '@inertiajs/core'
import type { LocaleCode } from '@/i18n'

export type Plan = 'free' | 'pro' | 'ultra'

/** The signed-in account: the same shape as GET /v1/me (handlers/me). */
export type Me = {
  id: string
  email: string
  name: string
  image: string | null
  plan: Plan
  locale: LocaleCode | null
  settings: Record<string, unknown>
  createdAt: string
  isAdmin: boolean
}

declare module '@inertiajs/core' {
  export interface InertiaConfig {
    sharedPageProps: {
      name: string
      status?: string
      auth?: { user: Me }
    }
    flashDataType: {
      /** A word key under `auth` the sign-in page shows, such as googleNoEmail. */
      error?: string
    }
  }
}
