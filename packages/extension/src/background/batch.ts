// Batch apply, the background half. The Apply tab's Start hands us a list of
// prepared applications; we open each in ONE apply tab, with the next job
// already loading in ONE background tab (never more than two tabs). The page
// script (content/batch.ts) fills it and watches for the thank-you page; the
// person always presses the site's own submit.
//
// The run's state is ApplyBatchState in device storage, so it survives this
// worker sleeping and the browser restarting. Every listener is registered at
// the top level and reads the state from storage. Plans are cached in memory
// only (refetched after a sleep): the API keeps them.
//
// Pauses: the person (Pause, or Stay after a send), the apply tab closed (the
// current job goes back to ready), the tab left the job's site, or the browser
// / extension restarted. Resume carries on from the same job.

import type { ApplyOutcomeInput, ApplyPlan } from '@lazyhundred/shared'
import type { ApplyContext, Msg } from '../lib/messaging'
import * as account from '../lib/account'
import * as api from '../lib/api'
import * as store from '../lib/store'
import { APPLY_BATCH_MAX, type ApplyBatchState, type ApplyPauseReason, type ApplyResult, type UnsavedOutcome } from '../lib/types'

/** Redirects within this long after a job's page first loads still count as landing. */
const LANDING_MS = 15_000

const plans = new Map<string, ApplyPlan>()

const BATCH_TYPES = [
  'batchStart',
  'batchPause',
  'batchResume',
  'batchStop',
  'applyContext',
  'applySubmitClicked',
  'applyCaptured',
  'applyOutcome',
  'applyNext',
  'applySubmitRejected',
  'batchConfirmSent',
  'applyNoForm',
] as const
type BatchMsg = Extract<Msg, { type: (typeof BATCH_TYPES)[number] }>

export function isBatchMsg(msg: Msg): msg is BatchMsg {
  return (BATCH_TYPES as readonly string[]).includes(msg.type)
}

// One change to the run at a time: an outcome, a closed tab and a Resume can
// arrive together, and each reads the state, talks to the API and opens tabs.
let chain: Promise<unknown> = Promise.resolve()
function serial<T>(task: () => Promise<T>): Promise<T> {
  const run = chain.then(task, task)
  chain = run.catch(() => undefined)
  return run
}

/**
 * Tabs this worker opened for the run. A new tab's page can ask for its job
 * before the state naming the tab is saved; it still counts as the run's.
 */
const openedTabs = new Set<number>()

/** The apply tab, the preloaded next tab, or a tab just opened for one of them. */
function isRunTab(state: ApplyBatchState, tabId: number | undefined): boolean {
  return tabId !== undefined && (tabId === state.tabId || tabId === state.nextTabId || openedTabs.has(tabId))
}

const getState = () => store.get('applyBatch')
const save = (state: ApplyBatchState | null) => store.set('applyBatch', state)

export function handleBatchMsg(msg: BatchMsg, sender: chrome.runtime.MessageSender): Promise<unknown> {
  switch (msg.type) {
    case 'batchStart':
      return serial(() => start(msg.ids, msg.windowId))
    case 'batchPause':
      return serial(() => pause('person'))
    case 'batchResume':
      return serial(resume)
    case 'batchStop':
      return serial(stop)
    case 'applyContext':
      // Every page asks while a run is on. Only the run's own tabs wait their
      // turn in the queue; any other page gets its "no" at once.
      return getState().then((state) => (state && isRunTab(state, sender.tab?.id) ? serial(() => contextFor(sender)) : null))
    case 'applySubmitClicked':
      return serial(async () => {
        const state = await getState()
        if (!state || state.ids[state.index] !== msg.itemId) return { ok: false }
        // Kept with the session's account copy: the thank-you page may be a new page.
        await account.saveSubmitSnapshot(msg.itemId, msg.snapshot)
        await save({ ...state, submitClickedAt: Date.now() })
        return { ok: true }
      })
    case 'applyCaptured':
      return (async () => {
        try {
          const plan = await api.postCaptured(msg.itemId, { questions: msg.questions })
          plans.set(msg.itemId, plan)
          return plan
        } catch (e) {
          return { error: failureCode(e) }
        }
      })()
    case 'applyOutcome':
      return serial(() => outcome(msg.itemId, msg.outcome))
    case 'applySubmitRejected':
      return serial(async () => {
        const state = await getState()
        if (!state || state.ids[state.index] !== msg.itemId) return { ok: true }
        // The snapshot stays until the job is settled ("I sent it" may still come), unless the person said No.
        if (msg.answeredNo) await account.takeSubmitSnapshot(msg.itemId)
        await save({ ...state, submitClickedAt: undefined, unsure: state.unsure === msg.itemId ? undefined : state.unsure })
        return { ok: true }
      })
    case 'applyNoForm':
      // The page had no form (an Apply button elsewhere on the site comes next):
      // the next page on the same site lands afresh instead of counting as leaving.
      return serial(async () => {
        const state = await getState()
        if (state && state.ids[state.index] === msg.itemId) await save({ ...state, reland: true })
        return { ok: true }
      })
    case 'batchConfirmSent':
      return serial(() => confirmSent(msg.itemId, msg.sent))
    case 'applyNext':
      return serial(async () => {
        const state = await getState()
        if (state && !state.paused && state.ids[state.index] === msg.itemId) await advance(state)
        return { ok: true }
      })
  }
}

// ---------- the run ----------

async function start(ids: string[], windowId: number): Promise<{ ok: true } | { error: string }> {
  const list = [...new Set(ids)].slice(0, APPLY_BATCH_MAX)
  if (!list.length) return { error: 'NOTHING_READY' }
  const old = await getState()
  if (old) {
    const ended = await finishRun(old, true)
    if ('error' in ended) return ended
  }
  const state: ApplyBatchState = {
    userId: (await store.get('auth'))?.userId,
    ids: list,
    index: 0,
    windowId,
    tabId: null,
    nextTabId: null,
    nextId: null,
    paused: false,
    results: {},
    startedAt: Date.now(),
  }
  await save(state)
  return openCurrent(state)
}

async function pause(reason: ApplyPauseReason): Promise<{ ok: true }> {
  const state = await getState()
  if (state && !state.paused) await save({ ...state, paused: true, pauseReason: reason })
  return { ok: true }
}

async function resume(): Promise<{ ok: true } | { error: string }> {
  let found = await getState()
  if (!found) return { ok: true }
  if (found.unsure) return { error: 'UNSURE' } // the panel asks first: did it send?
  // An outcome the API didn't take yet goes first; still failing, the run stays paused.
  try {
    found = await saveUnsaved(found)
  } catch (e) {
    return { error: failureCode(e) }
  }
  const state: ApplyBatchState = { ...found, paused: false, pauseReason: undefined }
  const id = state.ids[state.index]
  if (!id || state.results[id]) {
    await save(state)
    return advance(state)
  }
  // The page may still be open and part-way filled (or watching for its
  // thank-you page): don't throw that away.
  const running =
    state.tabId !== null &&
    (await tabAlive(state.tabId)) &&
    (await contextForTab(state, state.tabId, true).then((ctx) =>
      ctx
        ? chrome.tabs
            .sendMessage<Msg, { running?: boolean } | undefined>(state.tabId!, { type: 'applyActivate', ctx })
            .then((r) => !!r?.running)
            .catch(() => false)
        : false,
    ))
  if (running) {
    await save(state)
    await chrome.tabs.update(state.tabId!, { active: true }).catch(() => undefined)
    return { ok: true }
  }
  // Submit was pressed and nothing is watching any more: never reopen it unasked.
  if (maybeSentId(found)) {
    await save({ ...found, unsure: maybeSentId(found) })
    return { error: 'UNSURE' }
  }
  await save(state)
  return openCurrent(state)
}

/** Failures that may pass (connection, server, sign-in): the run holds and tries again. */
const TRANSIENT = new Set(['OFFLINE', 'RATE_LIMITED', 'INTERNAL', 'UNAUTHENTICATED'])
const isTransient = (e: unknown) => e instanceof api.ApiFailure && TRANSIENT.has(e.code)

/**
 * Sends the outcome the API didn't take earlier and counts it. A send's
 * answers come from the session copy; if those are gone (browser restart),
 * it is recorded as sent without them. Throws only on a failure that may
 * pass; one that won't (answers refused, the item deleted elsewhere) is
 * settled here so the run never gets stuck on it: refused answers are sent
 * again without them, and if that fails too the outcome is dropped.
 */
async function saveUnsaved(state: ApplyBatchState): Promise<ApplyBatchState> {
  const u = state.unsaved
  if (!u) return state
  let body: ApplyOutcomeInput
  if (u.outcome === 'submitted') {
    const pending = await account.getPendingOutcome()
    body = pending?.itemId === u.itemId ? pending.outcome : { outcome: 'submitted', answers: [], extra: [] }
  } else {
    const { itemId: _, ...rest } = u
    body = rest
  }
  try {
    await api.postOutcome(u.itemId, body)
  } catch (e) {
    if (isTransient(e)) throw e
    const refused = e instanceof api.ApiFailure && e.code === 'VALIDATION_FAILED'
    if (refused && body.outcome === 'submitted' && (body.answers?.length || body.extra?.length)) {
      try {
        await api.postOutcome(u.itemId, { outcome: 'submitted', answers: [], extra: [], resumeId: body.resumeId ?? null })
      } catch (e2) {
        if (isTransient(e2)) throw e2
      }
    }
    // Anything else won't pass by trying again: dropped, and the run moves on.
  }
  await account.setPendingOutcome(null)
  if (u.outcome === 'submitted') refreshAccount()
  const next: ApplyBatchState = { ...state, unsaved: undefined, results: { ...state.results, [u.itemId]: u.outcome } }
  await save(next)
  return next
}

/** The answer to "did it go through?" after the apply tab closed right after submit. */
async function confirmSent(itemId: string, sent: boolean): Promise<{ ok: true } | { error: string }> {
  const state = await getState()
  if (!state || maybeSentId(state) !== itemId) return { ok: true }
  if (!sent) {
    await api.postOutcome(itemId, { outcome: 'release' }).catch(() => undefined)
    await account.takeSubmitSnapshot(itemId)
    await save({ ...state, unsure: undefined, submitClickedAt: undefined })
    return { ok: true }
  }
  const snap = await account.takeSubmitSnapshot(itemId)
  if (snap) await account.setPendingOutcome({ itemId, outcome: { outcome: 'submitted', ...snap } })
  const marked: ApplyBatchState = { ...state, unsure: undefined, submitClickedAt: undefined, unsaved: { itemId, outcome: 'submitted' } }
  await save(marked)
  try {
    await saveUnsaved(marked)
  } catch (e) {
    return { error: failureCode(e) } // kept: Resume tries again
  }
  return { ok: true }
}

async function stop(): Promise<{ ok: true } | { error: string }> {
  const state = await getState()
  return state ? finishRun(state, true) : { ok: true }
}

/**
 * Ends the run. Never while something about the current job is unsettled:
 * an outcome the API hasn't taken (stays paused: NOT_SAVED), or a submit that
 * may have gone through (the person answers first: UNSURE). Otherwise the
 * unfinished job goes back to ready, the preloaded tab closes, the state goes.
 */
async function finishRun(state: ApplyBatchState, release: boolean): Promise<{ ok: true } | { error: string }> {
  try {
    state = await saveUnsaved(state)
  } catch {
    await save({ ...state, paused: true, pauseReason: 'offline' })
    return { error: 'NOT_SAVED' }
  }
  const id = state.ids[state.index]
  if (release && maybeSentId(state)) {
    await save({ ...state, unsure: maybeSentId(state), paused: true, pauseReason: state.pauseReason ?? 'person' })
    return { error: 'UNSURE' }
  }
  if (release && id && !state.results[id]) await api.postOutcome(id, { outcome: 'release' }).catch(() => undefined)
  if (state.nextTabId !== null) await chrome.tabs.remove(state.nextTabId).catch(() => undefined)
  plans.clear()
  await account.clearApplyInFlight()
  await save(null)
  return { ok: true }
}

/**
 * The job submit was pressed on, when nothing settled it yet (no thank-you
 * page seen, no sign it was refused, no answer from the person): it may have
 * been sent, so it is never released or reopened without asking.
 */
function maybeSentId(state: ApplyBatchState): string | undefined {
  if (state.unsure) return state.unsure
  const id = state.ids[state.index]
  if (id && state.submitClickedAt && !state.results[id] && state.unsaved?.itemId !== id) return id
  return undefined
}

async function advance(state: ApplyBatchState): Promise<{ ok: true } | { error: string }> {
  const next: ApplyBatchState = {
    ...state,
    index: state.index + 1,
    submitClickedAt: undefined,
    landedHost: undefined,
    landedAt: undefined,
    landedPath: undefined,
    reland: undefined,
  }
  await save(next)
  return openCurrent(next)
}

/**
 * Claims the job at `state.index` (skipping finished ones and ones that can't
 * be claimed) and shows it in the apply tab: the preloaded tab when it holds
 * this job, else the apply tab navigates, else a new tab. Then preloads the next.
 */
async function openCurrent(state: ApplyBatchState): Promise<{ ok: true } | { error: string }> {
  for (;;) {
    const id = state.ids[state.index]
    if (!id) {
      await finishRun(state, false)
      return { ok: true }
    }
    if (state.results[id]) {
      state = { ...state, index: state.index + 1 }
      continue
    }
    let plan: ApplyPlan
    try {
      plan = await claim(id)
    } catch (e) {
      const code = failureCode(e)
      // Can't reach the API or not signed in: hold the run rather than burn through it.
      if (code === 'OFFLINE' || code === 'UNAUTHENTICATED' || code === 'RATE_LIMITED' || code === 'INTERNAL') {
        await save({ ...state, paused: true, pauseReason: 'offline' })
        return { error: code }
      }
      state = { ...state, results: { ...state.results, [id]: 'failed' }, index: state.index + 1 }
      await save(state)
      continue
    }
    plans.set(id, plan)
    state = { ...state, submitClickedAt: undefined, landedHost: undefined, landedAt: undefined, landedPath: undefined }

    if (state.nextTabId !== null && state.nextId === id && (await tabAlive(state.nextTabId))) {
      // Milestone B: the next job is already loaded in the background tab.
      const old = state.tabId
      const tabId = state.nextTabId
      const loaded = await chrome.tabs.get(tabId).catch(() => null)
      const landed = loaded?.url ? parseUrl(loaded.url) : null
      state = {
        ...state,
        tabId,
        nextTabId: null,
        nextId: null,
        landedHost: landed?.hostname,
        landedPath: landed ? jobBase(landed.pathname) : undefined,
        landedAt: landed ? Date.now() : undefined,
      }
      await save(state)
      await chrome.tabs.update(tabId, { active: true }).catch(() => undefined)
      if (old !== null && old !== tabId) await chrome.tabs.remove(old).catch(() => undefined)
      // The page takes over if it was waiting; one that loaded while the run
      // was paused (or not at all yet) is loaded again as the apply tab.
      const ctx = await contextForTab(state, tabId, true)
      const running = ctx
        ? await chrome.tabs
            .sendMessage<Msg, { running?: boolean } | undefined>(tabId, { type: 'applyActivate', ctx })
            .then((r) => !!r?.running)
            .catch(() => false)
        : false
      if (!running) await chrome.tabs.update(tabId, { url: plan.url }).catch(() => undefined)
    } else if (state.tabId !== null && (await tabAlive(state.tabId))) {
      // Milestone A: one apply tab, reused.
      await save(state)
      await chrome.tabs.update(state.tabId, { url: plan.url, active: true })
    } else {
      const tab = await chrome.tabs
        .create({ windowId: state.windowId, url: plan.url, active: true })
        .catch(() => chrome.tabs.create({ url: plan.url, active: true }))
      if (tab.id !== undefined) openedTabs.add(tab.id)
      state = { ...state, tabId: tab.id ?? null, windowId: tab.windowId }
      await save(state)
    }
    await preloadNext(state)
    return { ok: true }
  }
}

/** Claims a job for this run (ready / needs you / already applying → applying). */
const claim = (id: string): Promise<ApplyPlan> => api.startItem(id)

/** Opens the following job in a background tab beside the apply tab, without claiming it. */
async function preloadNext(state: ApplyBatchState): Promise<void> {
  const nextId = state.ids.slice(state.index + 1).find((id) => !state.results[id])
  if (state.nextTabId !== null && state.nextId === nextId && (await tabAlive(state.nextTabId))) return
  if (state.nextTabId !== null) await chrome.tabs.remove(state.nextTabId).catch(() => undefined)
  state = { ...state, nextTabId: null, nextId: null }
  if (!nextId || state.tabId === null) {
    await save(state)
    return
  }
  let plan = plans.get(nextId)
  if (!plan) {
    plan = await api.getPlan(nextId).catch(() => undefined)
    if (plan) plans.set(nextId, plan)
  }
  if (!plan || plan.status === 'submitted' || plan.status === 'skipped' || plan.status === 'failed') {
    await save(state)
    return
  }
  const current = await chrome.tabs.get(state.tabId).catch(() => null)
  if (!current) {
    await save(state)
    return
  }
  const tab = await chrome.tabs
    .create({ windowId: current.windowId, url: plan.url, active: false, index: current.index + 1 })
    .catch(() => null)
  if (tab?.id !== undefined) openedTabs.add(tab.id)
  await save({ ...state, nextTabId: tab?.id ?? null, nextId: tab?.id !== undefined ? nextId : null })
}

async function outcome(itemId: string, input: ApplyOutcomeInput): Promise<{ ok: true } | { error: string }> {
  const state = await getState()
  if (!state || !state.ids.includes(itemId)) return { ok: true }
  if (state.results[itemId] === 'submitted') return { ok: true } // already counted (SPA + new page)

  let body = input
  const snap = body.outcome === 'submitted' ? await account.takeSubmitSnapshot(itemId) : null
  if (snap && body.outcome === 'submitted' && !body.answers?.length && !body.extra?.length) {
    // The thank-you page is a new page: what the form held came with the submit click.
    body = { outcome: 'submitted', answers: snap.answers, extra: snap.extra, resumeId: snap.resumeId }
  }
  try {
    await api.postOutcome(itemId, body)
  } catch (e) {
    console.warn('[shortlisted] apply outcome not saved:', e)
    if (body.outcome === 'release') return { error: failureCode(e) }
    // Not recorded: hold the run; Resume sends it again first. A send's
    // answers wait in the session copy; the marker here is ids only.
    if (body.outcome === 'submitted') await account.setPendingOutcome({ itemId, outcome: body })
    const unsaved: UnsavedOutcome =
      body.outcome === 'needs_you' || body.outcome === 'failed'
        ? body.outcome === 'needs_you'
          ? { itemId, outcome: 'needs_you', reason: body.reason }
          : { itemId, outcome: 'failed', reason: body.reason }
        : { itemId, outcome: body.outcome }
    await save({ ...state, unsaved, submitClickedAt: undefined, paused: true, pauseReason: 'offline' })
    return { error: failureCode(e) }
  }
  if (body.outcome === 'release') return { ok: true }
  return recorded(state, itemId, body.outcome)
}

/** The API has the outcome: count it, and move on unless it was a send (the page counts down, then asks). */
async function recorded(state: ApplyBatchState, itemId: string, result: ApplyResult): Promise<{ ok: true }> {
  const next: ApplyBatchState = {
    ...state,
    results: { ...state.results, [itemId]: result },
    submitClickedAt: undefined,
    unsure: state.unsure === itemId ? undefined : state.unsure,
  }
  await save(next)
  if (result === 'submitted') {
    refreshAccount()
    return { ok: true }
  }
  // Skip / Later / closed: straight on to the next job.
  if (!next.paused && next.ids[next.index] === itemId) await advance(next)
  return { ok: true }
}

/** The tracker and the answer bank changed on the server: refresh this session's copy. */
function refreshAccount(): void {
  void account.load('answerBank').catch(() => undefined)
  void account.load('applications').catch(() => undefined)
}

// ---------- which tab is which ----------

async function contextFor(sender: chrome.runtime.MessageSender): Promise<ApplyContext | null> {
  const tabId = sender.tab?.id
  if (tabId === undefined) return null
  const state = await getState()
  if (!state) return null
  // A recorded send whose page went on to another page (a redirect after the
  // thank-you): move on without waiting for that page's countdown.
  const current = state.ids[state.index]
  if (tabId === state.tabId && sender.frameId === 0 && current && state.results[current] && !state.paused) {
    await advance(state)
    return null
  }
  // Paused, a page still gets its job when submit was pressed on it: it may be the thank-you page.
  const armed = !!state.submitClickedAt
  if (state.paused && !(armed && tabId === state.tabId)) return null
  const ctx = await contextForTab(state, tabId, false)
  if (!ctx || tabId !== state.tabId || sender.frameId !== 0 || !sender.url) return ctx

  // The apply tab's own page. Note where the job landed (an ATS can redirect
  // to the company's site); a redirect right after opening is still landing.
  // After that, a page off the job's path (another job on the same board, or
  // another site) pauses the run, unless submit was just pressed.
  const url = parseUrl(sender.url)
  if (!url) return null
  const settling = !!state.landedAt && Date.now() - state.landedAt < LANDING_MS
  const reland = state.reland && url.hostname === state.landedHost
  if (!state.landedHost || settling || reland) {
    await save({
      ...state,
      landedHost: url.hostname,
      landedPath: jobBase(url.pathname),
      landedAt: reland ? Date.now() : (state.landedAt ?? Date.now()),
      reland: undefined,
    })
    return ctx
  }
  if (armed) return ctx
  const plan = parseUrl(ctx.plan.url)
  const onJob =
    (url.hostname === state.landedHost && within(url.pathname, state.landedPath)) ||
    (!!plan && url.hostname === plan.hostname && within(url.pathname, jobBase(plan.pathname)))
  if (onJob) return ctx
  await save({ ...state, paused: true, pauseReason: 'left_page' })
  return null
}

/** A job page's path without its trailing /apply or /application step. */
const jobBase = (path: string) => path.replace(/\/+$/, '').replace(/\/(apply|application)$/i, '') || '/'
/** `path` is `base` or below it (`/jobs/12` is not below `/jobs/1`). */
const within = (path: string, base: string | undefined) =>
  base !== undefined && (base === '/' ? path === '/' : path.replace(/\/+$/, '') === base || path.startsWith(`${base}/`))

async function contextForTab(state: ApplyBatchState, tabId: number, forceActive: boolean): Promise<ApplyContext | null> {
  let itemId: string | null = null
  let active = false
  if (tabId === state.tabId) {
    itemId = state.ids[state.index] ?? null
    active = true
    if (itemId && state.results[itemId]) return null // finished: a reload of the thank-you page isn't a new job
  } else if (tabId === state.nextTabId && state.nextId) {
    itemId = state.nextId
  }
  if (!itemId) return null
  let plan = plans.get(itemId)
  if (!plan) {
    plan = await api.getPlan(itemId).catch(() => undefined)
    if (!plan) return null
    plans.set(itemId, plan)
  }
  return {
    itemId,
    plan,
    position: state.ids.indexOf(itemId) + 1,
    total: state.ids.length,
    active: active || forceActive,
    armed: active && !!state.submitClickedAt,
  }
}

// ---------- tabs, restarts, sign-out ----------

chrome.tabs.onRemoved.addListener((tabId) => {
  openedTabs.delete(tabId)
  void serial(async () => {
    const state = await getState()
    if (!state) return
    if (tabId === state.nextTabId) {
      await save({ ...state, nextTabId: null, nextId: null })
      return
    }
    if (tabId !== state.tabId) return
    // The person closed the apply tab: pause, and put the job back to ready —
    // unless submit was just pressed: it may have gone through, so the panel
    // asks before anything else happens to it.
    const id = state.ids[state.index]
    const unsure = maybeSentId(state)
    if (id && !state.results[id] && state.unsaved?.itemId !== id && !unsure) {
      await api.postOutcome(id, { outcome: 'release' }).catch(() => undefined)
    }
    if (state.nextTabId !== null) await chrome.tabs.remove(state.nextTabId).catch(() => undefined)
    await save({
      ...state,
      tabId: null,
      nextTabId: null,
      nextId: null,
      unsure,
      paused: true,
      pauseReason: state.paused ? state.pauseReason : 'tab_closed',
    })
  })
})

/**
 * Hold the run until the person resumes. After a browser restart tab ids mean
 * nothing (an old id can be another tab of theirs): forget them. After an
 * extension reload or update the tabs are still there, but their pages lost
 * our script.
 */
const pauseForRestart = (forgetTabs: boolean) =>
  void serial(async () => {
    const state = await getState()
    if (!state) return
    const tabsGone = forgetTabs || (state.tabId !== null && !(await tabAlive(state.tabId)))
    await save({
      ...state,
      tabId: tabsGone ? null : state.tabId,
      nextTabId: tabsGone ? null : state.nextTabId,
      nextId: tabsGone ? null : state.nextId,
      // The page that was watching for the thank-you page is gone: ask.
      unsure: maybeSentId(state),
      paused: true,
      pauseReason: state.paused ? state.pauseReason : 'extension_restarted',
    })
  })
chrome.runtime.onStartup.addListener(() => pauseForRestart(true))
chrome.runtime.onInstalled.addListener(() => pauseForRestart(false))

// Signing out ends the run (the API can't be told any more; stale claims free
// themselves after 30 minutes) — unless a send isn't recorded yet or may have
// happened: then the run stays, paused, so signing back in and Resume settle it.
export function endAccountRun(userId: string) {
  return serial(async () => {
    const state = await getState()
    if (!state) return
    if (state.nextTabId !== null) await chrome.tabs.remove(state.nextTabId).catch(() => undefined)
    plans.clear()
    if (state.unsaved || maybeSentId(state)) {
      await save({ ...state, userId, nextTabId: null, nextId: null, unsure: maybeSentId(state), paused: true, pauseReason: 'offline' })
      return
    }
    await save(null)
  })
}

export function prepareAccountRun(userId: string) {
  return serial(async () => {
    const state = await getState()
    if (state && state.userId !== userId) await save(null)
  })
}

// ---------- helpers ----------

async function tabAlive(tabId: number): Promise<boolean> {
  return !!(await chrome.tabs.get(tabId).catch(() => null))
}

function parseUrl(url: string): URL | null {
  try {
    return new URL(url)
  } catch {
    return null
  }
}

function failureCode(e: unknown): string {
  return e instanceof api.ApiFailure ? e.code : 'INTERNAL'
}
