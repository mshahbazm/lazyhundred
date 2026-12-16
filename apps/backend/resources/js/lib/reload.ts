/**
 * Following work the server does on the queue (a CV being read, a job fit being rated): while it runs, the
 * page reloads the props that show it every few seconds, so its status comes back on its own.
 */
import { router } from '@inertiajs/react'
import { useEffect, useState } from 'react'

/** How often to ask again, and how long to keep asking. */
const POLL_MS = 2500
const POLL_FOR_MS = 6 * 60 * 1000

/** While `active`, reloads the page's `only` props every few seconds, for up to six minutes by default. */
export function useReloadWhile(active: boolean, only: string[], duration = POLL_FOR_MS): { slow: boolean } {
  const [slow, setSlow] = useState(false)
  const key = only.join(',')
  useEffect(() => {
    setSlow(false)
    if (!active) return
    const started = Date.now()
    const timer = window.setInterval(() => {
      if (Date.now() - started > duration) {
        window.clearInterval(timer)
        setSlow(true)
        return
      }
      router.reload({ only: key.split(',') })
    }, POLL_MS)
    return () => window.clearInterval(timer)
  }, [active, key, duration])
  return { slow: active && slow }
}
