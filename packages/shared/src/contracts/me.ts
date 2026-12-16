// /v1/me: the signed-in person's account.
import type { Plan } from './plans'

export type Me = {
  id: string
  email: string
  name: string
  image: string | null
  plan: Plan
  locale: string | null
  settings: Record<string, unknown>
  createdAt: string
  /** Staff: the dashboard shows the admin area. */
  isAdmin: boolean
}
