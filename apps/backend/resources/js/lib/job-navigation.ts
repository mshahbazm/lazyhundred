import { router } from '@inertiajs/react'
import { jobsQuery, lastJobsSearch } from './jobs'
import { pageHref } from './me'

// Remember the source on this job's history entry. A direct link has no list to go back to.
const SOURCE = 'jobs.source'
export function jobLink(source: 'board' | 'saved') {
  return {
    // Load the page code alongside the job. Hovering over rows never queries the directory.
    prefetch: 'click' as const,
    onBefore: () => {
      void router.resolveComponent('Jobs/Show').catch(() => undefined)
    },
    onSuccess: () => router.remember(source, SOURCE),
  }
}

export function backToList() {
  if (router.restore(SOURCE)) {
    window.history.back()
    return false
  }
}

/** Resolve bare Jobs links before the request. A filter change (including Clear) owns its query. */
export function followJobsLinks(signedIn: boolean) {
  return router.on('before', ({ detail: { visit } }) => {
    const { url } = visit
    const board = pageHref('/jobs')
    if (visit.method !== 'get' || visit.preserveState || visit.prefetch) return
    if (url.origin !== location.origin || url.pathname !== board || url.search) return
    if (location.pathname === board && !new URLSearchParams(location.search).has('employer')) return false
    if (router.restore(SOURCE) === 'board') {
      window.history.back()
      return false
    }
    if (!signedIn) return
    const search = lastJobsSearch()
    if (search) url.search = jobsQuery(search)
  })
}
