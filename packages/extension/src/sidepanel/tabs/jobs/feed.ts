// The jobs list's data: the first page (cached for the browser session,
// lib/jobQuery.ts), more pages on demand, and the saved jobs.

import { useEffect, useMemo, useRef, useState } from 'react'
import type { SavedJob } from '@lazyhundred/shared'
import * as api from '../../../lib/api'
import type { JobFilterPrefs, JobListItem, JobSearch } from '../../../lib/types'
import {
  cacheKey,
  currentUser,
  editCachedJobs,
  notePlan,
  readJobsCache,
  toListQuery,
  writeJobsCache,
} from '../../../lib/jobQuery'
import { usePlan } from '../../live'
import { showToast } from '../../toast'

/** `pages`: how many pages the list holds (1 = only the first, the one that is cached). */
type Feed = api.JobsPage & { key: string; pages: number }

/**
 * The list's first page for these filters: from the session cache
 * when it has them (refetched behind it once older than two minutes), else
 * from the API. A plan change empties the cache and refetches.
 */
export function useJobFeed(search: JobSearch | undefined, prefs: JobFilterPrefs, enabled: boolean, failedText: string) {
  const query = useMemo(() => toListQuery(search, prefs), [search, prefs])
  const { plan } = usePlan()
  const key = [plan?.plan, plan?.limits.jobDelayHours, cacheKey(query)].join(':')
  const [feed, setFeed] = useState<Feed | null>(null)
  // 'idle' until the cache has been read: nothing flashes before a cached list.
  const [state, setState] = useState<'idle' | 'loading' | 'ready' | 'error'>('idle')
  const [loadingMore, setLoadingMore] = useState(false)
  const [attempt, setAttempt] = useState(0)
  const latest = useRef(key)
  const request = useRef<AbortController | null>(null)
  /** When a save or hide last changed the list: a refresh begun before it would undo it. */
  const editedAt = useRef(0)

  useEffect(() => {
    if (!enabled || plan === undefined) return
    const changed = latest.current !== key
    latest.current = key
    const controller = new AbortController()
    request.current = controller
    const { signal } = controller
    let timer: number | undefined
    setLoadingMore(false)
    const current = () => !signal.aborted
    const checkPlan = (user: string) =>
      plan ? notePlan(plan.plan, user).catch(() => false) : Promise.resolve(false)

    const fetchFirst = async () => {
      const startedAt = Date.now()
      const user = await currentUser()
      const planCall = user ? checkPlan(user) : Promise.resolve(false)
      const page = await api.listJobs(query, signal)
      if (current()) {
        setFeed((f) =>
          f && f.key === key && (f.pages > 1 || editedAt.current > startedAt)
            ? f // paged further, or changed since this began: a background refresh leaves the list alone
            : { key, ...page, pages: 1 },
        )
        setState('ready')
      }
      await planCall
      if (current() && user && plan) await writeJobsCache(key, { at: Date.now(), ...page }, user, startedAt)
    }

    void (async () => {
      const hit = plan ? await readJobsCache(key) : null
      if (!current()) return
      if (hit) {
        setFeed({ key, ...hit.entry, pages: 1 })
        setState('ready')
        if (!hit.fresh) return void fetchFirst().catch(() => undefined) // the cached list stays if this fails
        return
      }
      setState('loading')
      const load = () => void fetchFirst().catch(() => {
        if (current()) setState('error')
      })
      if (changed) timer = window.setTimeout(load, 350)
      else load()
    })()
    return () => {
      window.clearTimeout(timer)
      controller.abort()
    }
    // `key` stands for `query`.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, enabled, attempt, plan?.plan, plan === undefined])

  const loadMore = async () => {
    const cursor = feed?.nextCursor
    const signal = request.current?.signal
    if (!cursor || feed.key !== key || loadingMore || !signal || signal.aborted) return
    setLoadingMore(true)
    try {
      const page = await api.listJobs({ ...query, cursor }, signal)
      if (signal.aborted) return
      // Only onto the list this cursor came from (a refresh may have replaced it meanwhile).
      setFeed((f) => {
        if (!f || f.key !== key || f.nextCursor !== cursor) return f
        const seen = new Set(f.items.flatMap((job) => 'id' in job ? [job.id] : []))
        const added = page.items.filter((job) => !('id' in job) || !seen.has(job.id))
        // A card left at the end of the rows goes before the first row this page adds.
        const at = f.moreMatchesAt === 'end' ? (added.flatMap((job) => ('id' in job ? [job.id] : []))[0] ?? 'end') : f.moreMatchesAt
        return {
          ...f,
          items: [...f.items, ...added],
          nextCursor: page.nextCursor,
          pages: f.pages + 1,
          moreMatchesAt: at ?? page.moreMatchesAt,
        }
      })
    } catch {
      if (!signal.aborted) showToast(failedText)
    } finally {
      if (!signal.aborted) setLoadingMore(false)
    }
  }

  /** A save or hide on one job: the list on screen and the cached copies agree with it. */
  const editItems = (edit: (items: JobListItem[]) => JobListItem[]) => {
    editedAt.current = Date.now()
    setFeed((f) => (f ? { ...f, items: edit(f.items) } : f))
    void editCachedJobs(edit)
  }

  const shown = feed && feed.key === key ? feed : null
  return {
    feed: shown,
    state,
    loadingMore,
    loadMore,
    editItems,
    retry: () => setAttempt((n) => n + 1),
  }
}

/** Saved jobs: not cached, always the API's current list. */
export function useSavedJobs(enabled: boolean) {
  const [items, setItems] = useState<SavedJob[]>([])
  const [cursor, setCursor] = useState<string | null>(null)
  const [state, setState] = useState<'loading' | 'ready' | 'error'>('loading')
  const load = async (after?: string) => {
    if (!after) setState('loading')
    try {
      const page = await api.listSavedJobs(after)
      setItems((v) => (after ? [...v, ...page.items] : page.items))
      setCursor(page.nextCursor)
      setState('ready')
    } catch {
      setState('error')
    }
  }
  useEffect(() => {
    if (enabled) void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled])
  return { items, cursor, state, load }
}
