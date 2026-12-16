// API reads several screens share: the apply queue and the plan. One copy for every screen and one request in flight
// per kind. Each is read when a screen that shows it opens and when the panel
// regains focus; it is polled only while a screen asks for it and the panel is
// visible. Everything is forgotten on sign-out.

import { useEffect, useSyncExternalStore } from 'react'
import type { PreparedSummary } from '@lazyhundred/shared'
import type { PlanStatus } from '@lazyhundred/shared/plans'
import * as api from '../lib/api'
import * as store from '../lib/store'
import { useStore } from './hooks'

const POLL_MS = 15_000

/** What a shared read holds: the last value (undefined until one lands), and how the latest read went. */
interface Snapshot<T> {
  value: T | undefined
  failed: boolean
  loading: boolean
}

class SharedRead<T> {
  private snap: Snapshot<T> = { value: undefined, failed: false, loading: false }
  private subs = new Set<() => void>()
  private inflight: Promise<void> | null = null
  private again = false
  /** Bumped on sign-out, so a read started before it never lands after it. */
  private generation = 0
  private watchers = 0
  private pollers = 0
  private timer: number | undefined

  constructor(private read: () => Promise<T>) {}

  get = (): Snapshot<T> => this.snap

  subscribe = (cb: () => void): (() => void) => {
    this.subs.add(cb)
    return () => void this.subs.delete(cb)
  }

  private set(patch: Partial<Snapshot<T>>): void {
    this.snap = { ...this.snap, ...patch }
    for (const cb of this.subs) cb()
  }

  /** Reads it, or joins the read already under way. */
  load = (): Promise<void> => {
    if (this.inflight) return this.inflight
    const generation = this.generation
    this.set({ loading: true })
    const run = this.read()
      .then(
        (value) => {
          if (generation === this.generation) this.set({ value, failed: false, loading: false })
        },
        () => {
          if (generation === this.generation) this.set({ failed: true, loading: false })
        },
      )
      .finally(() => {
        if (this.inflight !== run) return // forgotten by a sign-out meanwhile
        this.inflight = null
        if (this.again) {
          this.again = false
          void this.load()
        }
      })
    this.inflight = run
    return run
  }

  /** Reads it again after a change: a read already under way may predate the change, so one more follows it. */
  refresh = (): void => {
    if (this.inflight) this.again = true
    else void this.load()
  }

  /** Changes the copy at once (an optimistic remove); a refresh brings the API's word. */
  update = (fn: (value: T) => T): void => {
    if (this.snap.value !== undefined) this.set({ value: fn(this.snap.value) })
  }

  reset(): void {
    this.generation++
    this.inflight = null
    this.again = false
    this.set({ value: undefined, failed: false, loading: false })
  }

  private onFocus = () => void this.load()
  private onTick = () => {
    if (document.visibilityState === 'visible') void this.load()
  }

  /** A screen showing it: read now, and again whenever the panel regains focus. */
  watch(): () => void {
    void this.load()
    if (this.watchers++ === 0) window.addEventListener('focus', this.onFocus)
    return () => {
      if (--this.watchers === 0) window.removeEventListener('focus', this.onFocus)
    }
  }

  /** A screen waiting on a change: read every POLL_MS while the panel is visible. */
  poll(): () => void {
    if (this.pollers++ === 0) this.timer = window.setInterval(this.onTick, POLL_MS)
    return () => {
      if (--this.pollers === 0) window.clearInterval(this.timer)
    }
  }
}

const queue = new SharedRead<PreparedSummary[]>(() => api.listQueue())
export const refreshQueue = queue.refresh
const plan = new SharedRead<PlanStatus>(() => api.getPlanStatus())

store.onChange('auth', (auth) => {
  if (auth) return
  queue.reset()
  plan.reset()
})

function useShared<T>(read: SharedRead<T>, poll: boolean): Snapshot<T> {
  const snap = useSyncExternalStore(read.subscribe, read.get)
  useEffect(() => read.watch(), [read])
  useEffect(() => (poll ? read.poll() : undefined), [read, poll])
  return snap
}

/** The run's position, so the queue is read again whenever the run moves. */
let lastRunKey: string | undefined

/**
 * The prepared applications (all statuses). `items` is undefined until the
 * first read lands; `failed` says the latest read failed. Read again whenever
 * a batch run moves on.
 */
export function useQueue(poll = false) {
  const [batch] = useStore('applyBatch')
  const runKey = batch ? `${batch.index}|${batch.paused}|${Object.keys(batch.results).length}` : 'none'
  useEffect(() => {
    if (lastRunKey !== undefined && lastRunKey !== runKey) queue.refresh()
    lastRunKey = runKey
  }, [runKey])
  const snap = useShared(queue, poll)
  return { items: snap.value, failed: snap.failed, loading: snap.loading, reload: queue.refresh, update: queue.update }
}

export function usePlan() {
  const snap = useShared(plan, false)
  const expires = snap.value?.expiresAt ? Date.parse(snap.value.expiresAt) : 0
  // A renewal or expiry can happen while a form stays open. Hide expired
  // actions immediately and check the server for the next period.
  useEffect(() => {
    if (!expires) return
    let timer: number
    const schedule = () => {
      const left = expires - Date.now()
      if (left <= 0) void plan.load()
      else timer = window.setTimeout(schedule, Math.min(left, 2_147_483_647))
    }
    schedule()
    return () => window.clearTimeout(timer)
  }, [expires])
  const value = expires && expires <= Date.now() ? null : snap.value ?? (snap.failed ? null : undefined)
  return { plan: value, free: value?.plan === 'free' }
}
