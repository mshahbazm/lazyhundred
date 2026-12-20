// Content script entry. Runs on every page: known ATS sites mount straight
// away, everywhere else content/detect.ts scores the page and the overlay
// appears only on a confident score. "Fill current tab" in the side panel
// forces it open regardless.

import { ApplyContext, FillState, Msg, PageContext, type ScoreFitPageReply, sendMsg } from '../lib/messaging'
import * as store from '../lib/store'
import { APP_URL } from '../lib/api'
import { failureText, getContent, type tOverlayContent } from './i18n-bridge'
import { GENERIC_ADAPTER, detectAdapter } from './adapters'
import { detectJobForm } from './detect'
import { attachResume, fieldContext, fillForm, watchSubmit, applyValue, isLetterField, fitsLetter, FillResult } from './engine'
import { type FailureInfo, base64ToBytes, bytesToBase64 } from '../lib/types'
import { TEMPLATES } from '@lazyhundred/cv/catalogue'
import { watchCombobox } from './combobox'
import { applicationControls, FormField, optionsOf, questionTypeOf } from './fields'
import { Overlay } from './overlay'
import { isDirectQuestion } from './profileMap'
import { readFieldValue } from './read'
import { runBatchPage } from './batch'
import type { PageAnswers, PageField, PageFilledField } from '@lazyhundred/shared'
import { fillMissing } from '@lazyhundred/shared/profile'

declare global {
  interface Window {
    __shortlistedLoaded?: boolean
  }
}

if (!window.__shortlistedLoaded) {
  window.__shortlistedLoaded = true
  void main()
}

// Only the top-level LazyHundred dashboard signals changes. A page hint
// never authenticates anyone. The worker checks both credentials itself.
function followDashboard() {
  const root = document.documentElement
  const check = async () => {
    const before = root.dataset.lazyhundredUser
    if (before === undefined) return
    const result = await sendMsg<{ userId?: string | null }>({ type: 'syncSession' }).catch(() => undefined)
    if (result?.userId !== undefined && before === root.dataset.lazyhundredUser && before !== (result.userId ?? '')) {
      location.reload()
    }
  }
  new MutationObserver(check).observe(root, { attributes: true, attributeFilter: ['data-lazyhundred-user'] })
  window.addEventListener('pageshow', (e) => { if (e.persisted) void check() })
  window.addEventListener('online', check)
  store.onChange('auth', (auth) => {
    const shown = root.dataset.lazyhundredUser
    if (shown !== undefined && shown !== (auth?.userId ?? '')) void check()
  })
  void check()
}

async function main() {
  if (window === window.top && location.origin === new URL(APP_URL).origin && !chrome.extension.inIncognitoContext) {
    followDashboard()
    return
  }

  // Batch apply (Apply tab → Start): only while a run is going does this page
  // ask the background whether it's the apply tab. Otherwise this is one
  // storage read, and the worker isn't woken.
  // One frame per tab runs it: the top frame, or an ATS's own embedded frame.
  // Other iframes (newsletters, chat widgets) are never filled by a run.
  const known = detectAdapter(location.href)
  const batch = await store.get('applyBatch').catch(() => null)
  // A paused run still asks when submit was pressed: this may be its thank-you page.
  if (batch && (!batch.paused || batch.submitClickedAt) && (window === window.top || known)) {
    const ctx = await sendMsg<ApplyContext | { error: string } | null>({ type: 'applyContext' }).catch(() => null)
    if (ctx && 'itemId' in ctx) {
      runBatchPage(ctx, known ?? GENERIC_ADAPTER).catch((e) => console.warn('[shortlisted] batch:', e))
      return
    }
  }
  normalMain()
}

function normalMain() {
  const known = detectAdapter(location.href)
  const adapter = known ?? GENERIC_ADAPTER

  // In iframes (Greenhouse embeds), only run when a form actually exists.
  const inIframe = window !== window.top
  const hasForm = () => !!document.querySelector('form input, form textarea') ||
    (known?.id === 'smartrecruiters' && applicationControls(document).length > 0)

  let handle: BootHandle | null = null

  const ensureBooted = async (): Promise<BootHandle | null> => {
    if (handle) return handle
    if (document.getElementById('shortlisted-overlay-host')) return null
    const s = await store.get('settings')
    // Re-check after the await — two mutation batches can race here.
    if (handle) return handle
    if (document.getElementById('shortlisted-overlay-host')) return null
    handle = boot(adapter, getContent(s.locale), s.locale)
    return handle
  }

  // Mount by ourselves only where we're sure: a known ATS, or a page the
  // detector is confident about. Everywhere else stays untouched until the
  // user asks for us via "Fill current tab".
  const shouldMount = async (): Promise<boolean> => {
    if (inIframe && !hasForm()) return false
    if (known) return true
    // Unset means on. Detection is the product working as intended, not an
    // extra; the switch exists only for someone who wants it off.
    const s = await store.get('settings')
    if (s.detectEverywhere === false) return false
    return detectJobForm().confident
  }

  // What we scored last time. Re-scoring is only worth it when the DOM gained
  // or lost fields — this script runs on every page in the browser, and most
  // mutations are animations and ads, not forms appearing.
  //
  // The URL is part of the key because the count alone is not enough: a job
  // board that swaps a listing view for an application view without a reload
  // can land on the same number of fields, and keying on the count alone would
  // skip the only scoring pass that mattered.
  let scoredKey = ''
  const currentKey = () => `${location.href}|${applicationControls(document).length}`

  const start = () => {
    if (document.getElementById('shortlisted-overlay-host')) return
    const key = currentKey()
    if (key === scoredKey) return
    scoredKey = key
    void shouldMount().then((yes) => {
      if (yes) void ensureBooted()
    })
  }

  if (document.readyState === 'complete' || document.readyState === 'interactive') start()
  else document.addEventListener('DOMContentLoaded', start)

  // The side panel's "Fill current tab": mount even where the detector said
  // no, then fill straight away. Only frames that actually hold fields answer,
  // so on an embedded ATS the iframe responds rather than the empty page around
  // it — and if nothing anywhere has fields, no frame replies and the side
  // panel can say so honestly. Fields outside a <form> count: React forms
  // frequently have none.
  const fieldSelector = 'input:not([type=hidden]), textarea, select'
  const fieldCount = () => applicationControls(document, fieldSelector).length
  const hasFillable = () => !!document.querySelector(fieldSelector) || (known?.id === 'smartrecruiters' && fieldCount() > 0)

  // Scoring walks every field label, and the side panel polls this while it is
  // open. Cache per (url, field count) — the same key main() uses to decide a
  // re-score is worth it, and for the same reason: the page only becomes a
  // different page when its fields or its URL change.
  let ctxScore: { key: string; detection: ReturnType<typeof detectJobForm> } | null = null
  const cachedDetection = () => {
    const key = currentKey()
    if (ctxScore?.key !== key) ctxScore = { key, detection: detectJobForm() }
    return ctxScore.detection
  }

  chrome.runtime.onMessage.addListener((msg: Msg, _sender, sendResponse) => {
    // Describe the page for the side panel's Home screen. Read-only: nothing
    // mounts, nothing fills. An iframe answers only when it holds fields, so an
    // embedded ATS form beats the empty page around it; the top frame always
    // answers so a job description with no form is still reported.
    if (msg.type === 'getPageContext') {
      const count = fieldCount()
      if (window !== window.top && !count) return
      const ctx: PageContext = {
        hasFields: count > 0,
        bubbleOpen: document.getElementById('shortlisted-overlay-host')?.hidden === false,
        isJobPage: cachedDetection().confident,
        knownAts: !!known,
        url: location.href,
        title: document.title.split(/[|\-–]/)[0]?.trim() ?? document.title,
        company: guessCompany(),
        ats: adapter.name,
        fieldCount: count,
      }
      sendResponse(ctx)
      return true
    }
    if (msg.type !== 'triggerFill') return
    if (!hasFillable()) return
    void (async () => {
      const h = await ensureBooted()
      h?.show()
      h?.fill()
      sendResponse({ handled: !!h })
    })()
    return true // async sendResponse
  })

  // SPA sites render the form late; re-check as the page settles. Scoring
  // walks every field label, so it runs debounced, not per mutation.
  if (adapter.observe || !known) {
    let timer: ReturnType<typeof setTimeout> | undefined
    const mo = new MutationObserver(() => {
      if (document.getElementById('shortlisted-overlay-host')) return
      clearTimeout(timer)
      timer = setTimeout(start, 400)
    })
    mo.observe(document.documentElement, { childList: true, subtree: true })
    setTimeout(() => {
      mo.disconnect()
      clearTimeout(timer)
    }, 60_000)
  }
}

/** What main() keeps hold of after boot, so a later message can drive the UI. */
interface BootHandle {
  show: () => void
  fill: () => void
}

function boot(adapter: ReturnType<typeof detectAdapter> & {}, t: tOverlayContent, uiLocale?: string): BootHandle {
  let generation = 0
  let state: FillState | null = null
  let lastResult: FillResult | null = null
  let attachedLabel: string | null = null
  let attachedResumeId: string | null = null
  // Last answer saved per field — stops the form listeners from re-saving what
  // the panel just applied (applyValue fires the same change/blur events).
  const lastSaved = new WeakMap<FormField, string>()

  const answerType = (field: FormField) =>
    field.kind === 'select' || field.kind === 'combobox'
      ? ('select' as const)
      : field.kind === 'radio'
        ? ('boolean' as const)
        : ('text' as const)

  const saveAnswer = (field: FormField, answer: string) => {
    lastSaved.set(field, answer)
    if (isLetterField(field)) return
    void sendMsg({
      type: 'saveAnswer',
      questionRaw: field.label,
      answer,
      answerType: answerType(field),
      jobUrl: location.href,
    })
    void sendMsg({ type: 'resolvePending', questionRaw: field.label, jobUrl: location.href })
  }

  // If the user answers an open question directly in the form (instead of the
  // panel), remember it too — same bank, same one-time capture.
  const watchUnknownFields = (fields: FormField[]) => {
    const owner = generation
    for (const field of fields) {
      const capture = () => {
        if (owner !== generation) return
        const value = readFieldValue(field)
        if (!value || value === lastSaved.get(field)) return
        saveAnswer(field, value)
        overlay.markAnsweredFromForm(field, value)
      }
      // Custom dropdowns emit no change/blur we can trust, so watch what they
      // render instead. Without this, picking an option in the form left the
      // panel still showing the question as unanswered.
      if (field.kind === 'combobox') {
        watchCombobox(field.el, capture)
        continue
      }
      for (const el of field.radioGroup ?? [field.el]) {
        el.addEventListener('change', capture)
        el.addEventListener('blur', capture)
      }
    }
  }

  // The CV the user explicitly chose from the fill menu — beats the default.
  let preferredResumeId: string | null = null

  const doFill = async () => {
    const owner = generation
    overlay.setBusy()
    const current = await sendMsg<FillState>({ type: 'getFillState' })
    if (generation !== owner) return
    state = current
    // An empty profile fills nothing: ask for the basics first.
    const gaps = fillMissing(state.profile)
    if (gaps.length) return overlay.renderNeedsProfile(gaps)
    const result = await fillForm(adapter, state)
    if (generation !== owner) return
    lastResult = result
    await afterFill()
  }

  const afterFill = async () => {
    if (!state || !lastResult) return
    // Report fresh unknowns to the pending queue (side panel badge).
    const pending = lastResult.unknown.filter((f) => !isLetterField(f))
    if (pending.length) {
      const msg: Msg = {
        type: 'capturePending',
        questions: pending.map((f) => ({
          questionRaw: f.label,
          fieldCtx: fieldContext(f, adapter.name),
          type: questionTypeOf(f),
          options: optionsOf(f),
          jobUrl: location.href,
        })),
      }
      void sendMsg(msg)
    }
    // Count reuse on bank hits.
    for (const f of lastResult.filled) {
      if (f.bankAnswerId) void sendMsg({ type: 'markAnswerUsed', answerId: f.bankAnswerId, jobUrl: location.href })
    }

    // Attach the chosen CV (menu pick beats default) if there's a resume field.
    attachedLabel = null
    const chosen =
      (preferredResumeId && state.resumes.find((r) => r.id === preferredResumeId)) ||
      state.resumes.find((r) => r.isDefault) ||
      state.resumes[0]
    if (chosen && lastResult.resumeFields.length) {
      const ok = await attachById(chosen.id)
      if (ok) attachedLabel = chosen.label
    }

    overlay.renderResult(lastResult, state.resumes, attachedLabel)
    watchUnknownFields(lastResult.unknown)
    void runFillAssist(lastResult)
  }

  const overlay = new Overlay(t, {
    onFill: () => void doFill(),

    onAnswer: (field: FormField, answer: string) => {
      saveAnswer(field, answer)
      void applyValue(field, answer)
    },

    onUploadResume: async (file: File) => {
      const base64 = bytesToBase64(await file.arrayBuffer())
      const res = await sendMsg<{ id: string; resumes: FillState['resumes'] } | null>({
        type: 'saveResume',
        base64,
        fileName: file.name,
      })
      if (!res || !state || !lastResult) return
      state.resumes = res.resumes
      let ok = false
      for (const f of lastResult.resumeFields) {
        if (attachResume(f, base64, file.name)) ok = true
      }
      attachedResumeId = ok ? res.id : null
      attachedLabel = ok ? (res.resumes.find((r) => r.id === res.id)?.label ?? null) : null
      overlay.renderResult(lastResult, state.resumes, attachedLabel)
    },

    onPickResume: async (resumeId: string) => {
      const ok = await attachById(resumeId)
      if (ok && state && lastResult) {
        const r = state.resumes.find((x) => x.id === resumeId)
        attachedLabel = r?.label ?? null
        overlay.renderResult(lastResult, state.resumes, attachedLabel)
      }
    },

    onFillMenu: async () => {
      const owner = generation
      const snapshot = state ?? await sendMsg<FillState>({ type: 'getFillState' })
      if (owner !== generation) return
      state = snapshot
      const styleNames: Record<string, string> = {
        harvard: t.tplHarvard, atlas: t.tplAtlas, onyx: t.tplOnyx, azure: t.tplAzure,
        meridian: t.tplMeridian, regent: t.tplRegent, pivot: t.tplPivot, coral: t.tplCoral,
        ivory: t.tplIvory, slate: t.tplSlate, amber: t.tplAmber, mint: t.tplMint,
      }
      overlay.showFillMenu(
        state.resumes.map(({ id, label, isDefault }) => ({ id, label, isDefault })),
        TEMPLATES.map(({ id }) => ({ id, name: styleNames[id] ?? id })),
      )
    },

    onPickCv: async (resumeId: string) => {
      preferredResumeId = resumeId
      if (lastResult && state) {
        // Already filled: just swap the attachment.
        const ok = await attachById(resumeId)
        const r = state.resumes.find((x) => x.id === resumeId)
        attachedLabel = ok ? (r?.label ?? null) : null
        overlay.renderResult(lastResult, state.resumes, attachedLabel)
      } else {
        void doFill()
      }
    },

    onTailor: async (templateId: string, note: string) => {
      if (!hasPro()) return void refreshAccess()
      const owner = generation
      // Full-panel spinner — tailoring takes seconds and must LOOK alive.
      overlay.showSpinner(t.tailoringCv)
      const res = await sendMsg<{ id?: string; label?: string; error?: FailureInfo }>({
        type: 'tailorAttach',
        jobText: jobPageText(),
        templateId,
        note: note || undefined,
      })
      if (owner !== generation) return
      if (!hasPro()) return overlay.renderIdle()
      if (!res?.id) {
        // Put the panel back the way it was, then surface the error.
        if (lastResult && state) overlay.renderResult(lastResult, state.resumes, attachedLabel)
        else overlay.renderIdle()
        overlay.aiNote(res?.error ? failureText(t, res.error) : t.tailoringFailed)
        return
      }
      preferredResumeId = res.id
      if (lastResult) {
        state = await sendMsg<FillState>({ type: 'getFillState' })
        const ok = await attachById(res.id)
        attachedLabel = ok ? (res.label ?? null) : null
        overlay.renderResult(lastResult, state.resumes, attachedLabel)
      } else {
        void doFill()
      }
    },

    onUpdateProfile: () => {
      void sendMsg({ type: 'openProfile' })
    },

    onSetUpProfile: () => {
      void sendMsg({ type: 'openProfile' })
    },

    // Open the attached CV in a new tab — Chrome's own PDF viewer, straight
    // from the stored bytes. What you preview is exactly what's attached.
    onPreviewCv: async () => {
      if (!attachedResumeId) return
      const data = await sendMsg<{ base64: string; fileName: string } | null>({
        type: 'getResumeData',
        resumeId: attachedResumeId,
      })
      if (!data) return
      const blob = new Blob([base64ToBytes(data.base64) as BlobPart], { type: 'application/pdf' })
      window.open(URL.createObjectURL(blob), '_blank')
    },

    onScoreFit: async () => {
      if (!hasPro()) return void refreshAccess()
      const owner = generation
      overlay.renderFitLoading()
      const res = await sendMsg<ScoreFitPageReply | undefined>({ type: 'scoreFitPage', jobText: jobPageText(), jobUrl: location.href })
      if (generation !== owner) return
      if (!hasPro()) return overlay.renderIdle()
      if (res && 'fit' in res) {
        overlay.renderFitResult({ score: res.fit.score, verdict: res.fit.verdict, strengths: res.fit.strengths, gaps: res.fit.gaps })
      } else {
        overlay.renderFitResult(null, res ? failureText(t, res.error) : t.scoringFailedRetry)
      }
    },
  })

  // Session sync updates existing tabs as well. In particular a Pro user's
  // actions disappear on sign-out or a switch to a free account.
  let accessCheck = 0
  let expiryTimer: number | undefined
  let proUntil = 0
  const hasPro = () => proUntil > Date.now()
  const refreshAccess = async () => {
    const check = ++accessCheck
    const until = await sendMsg<number>({ type: 'overlayAccess' }).catch(() => 0)
    if (check !== accessCheck) return
    window.clearTimeout(expiryTimer)
    proUntil = until === Number.MAX_SAFE_INTEGER ? Infinity : until
    overlay.setPro(hasPro())
    // A long-running application page can outlast the subscription.
    if (hasPro() && Number.isFinite(until)) {
      expiryTimer = window.setTimeout(refreshAccess, Math.min(until - Date.now(), 2_147_483_647))
    }
  }
  chrome.runtime.onMessage.addListener((msg: Msg) => {
    if (msg.type === 'overlayAccessChanged') void refreshAccess()
  })
  window.addEventListener('focus', refreshAccess)
  void refreshAccess()

  async function attachById(resumeId: string): Promise<boolean> {
    if (!lastResult) return false
    const data = await sendMsg<{ base64: string; fileName: string } | null>({
      type: 'getResumeData',
      resumeId,
    })
    if (!data) return false
    let ok = false
    for (const f of lastResult.resumeFields) {
      if (attachResume(f, data.base64, data.fileName)) ok = true
    }
    if (ok) attachedResumeId = resumeId
    return ok
  }

  // Our backend's AI (POST /v1/apply/page-answers), ONE batched call covering two lists:
  //  - fields the deterministic pass couldn't answer (answered from the
  //    account's profile + answer bank, on the server), and
  //  - EVERY auto-filled field for review. The trigger is doubt (an
  //    unanswered field or an option pick) — but once the call
  //    happens anyway, reviewing the certain fills too is nearly free and
  //    catches the sneakiest error: a right value in a mis-labeled field.
  // AI values are applied but NOT banked; confirming or editing banks them.
  let assistRequest = 0
  const runFillAssist = async (result: FillResult) => {
    const request = ++assistRequest
    const unknown = result.unknown.filter((f) => !isDirectQuestion(f.label) && (state?.pro || !isLetterField(f))).slice(0, 40)
    const doubts = result.filled.some(
      (f) => f.field.kind === 'select' || f.field.kind === 'radio' || f.field.kind === 'combobox',
    )
    if (unknown.length === 0 && !doubts) return
    const uncertain = result.filled.filter((f) => !isLetterField(f.field) && !isDirectQuestion(f.field.label)).slice(0, 40)
    if (!unknown.length && !uncertain.length) return
    overlay.aiNote(t.aiWorking(unknown.length + uncertain.length))
    // Within the route's limits (2,000 characters a question, 500 options of 500).
    const options = (f: FormField) => optionsOf(f)?.slice(0, 500).map((o) => o.slice(0, 500))
    const fields: PageField[] = unknown.map((f, i) => ({
      id: i,
      // Preserve the role when only the input name identifies a letter.
      question: (isLetterField(f) ? `cover_letter: ${f.label}` : f.label).slice(0, 2000),
      kind: f.kind,
      required: f.required || undefined,
      maxLength: fieldMaxLength(f),
      options: options(f),
    }))
    const verify: PageFilledField[] = uncertain.map((f, i) => ({
      id: i,
      question: f.field.label.slice(0, 2000),
      kind: f.field.kind,
      options: options(f.field),
      maxLength: fieldMaxLength(f.field),
      currentValue: f.value.slice(0, 20_000),
    }))
    const before = new Map([...unknown, ...uncertain.map((f) => f.field)].map((f) => [f, readFieldValue(f)]))
    // No AI on the server, not signed in, today's answers spent: the fields simply stay with the person.
    const res = await sendMsg<Partial<PageAnswers> & { error?: FailureInfo }>({
      type: 'answerPage',
      input: { fields, verify, pageUrl: location.href.slice(0, 2000), pageText: jobPageText() },
    })
    if (request !== assistRequest) return
    if (!res?.results) {
      overlay.aiNote('')
      return
    }
    let touched = 0
    for (const r of res.results) {
      if (r.value == null) continue
      const field = unknown[r.id]
      if (!field || !field.el.isConnected || readFieldValue(field) !== before.get(field)) continue
      if (fieldMaxLength(field) && r.value.length > fieldMaxLength(field)!) continue
      if (isLetterField(field) && (!hasPro() || !fitsLetter(field, r.value))) continue
      lastSaved.set(field, r.value) // keep the form listeners from banking AI output
      if (await applyValue(field, r.value)) {
        touched++
        overlay.markAiFilled(field, r.value)
      }
    }
    for (const cor of res.corrections ?? []) {
      const field = uncertain[cor.id]?.field
      if (!field || !field.el.isConnected || readFieldValue(field) !== before.get(field)) continue
      if (fieldMaxLength(field) && cor.value.length > fieldMaxLength(field)!) continue
      lastSaved.set(field, cor.value)
      if (await applyValue(field, cor.value)) touched++
    }
    overlay.aiNote(touched > 0 ? t.aiFilledNote(touched) : '')
  }

  // An already open form must forget the previous account's CV menu,
  // answers and pending suggestions without changing the page's fields.
  store.onChange('auth', (auth) => {
    if (auth) return void refreshAccess()
    accessCheck++
    proUntil = 0
    window.clearTimeout(expiryTimer)
    overlay.setPro(false)
    generation++
    assistRequest++
    state = null
    lastResult = null
    preferredResumeId = attachedResumeId = attachedLabel = null
    overlay.renderIdle()
  })

  // Flag jobs written in a language the profile doesn't list. Detection is
  // local (Chrome's built-in detector); English is assumed known — the whole
  // product operates in English-language job markets.
  void (async () => {
    try {
      const languages = await sendMsg<string[]>({ type: 'profileLanguages' })
      const known = languages.map((lang) => lang.toLowerCase().slice(0, 2))
      if (known.length === 0) return
      const pageLang = await detectPageLanguage()
      if (!pageLang || pageLang === 'en' || known.includes(pageLang)) return
      const name =
        new Intl.DisplayNames([uiLocale ?? 'en'], { type: 'language' }).of(pageLang) ?? pageLang
      overlay.showLanguageNotice(t.languageNotice(name))
    } catch {
      // Detection is best-effort; no notice beats a wrong notice.
    }
  })()

  // A detected form alone is never permission to track a submission.
  watchSubmit(adapter, () => {
    if (!lastResult) return
    void sendMsg({
      type: 'recordApplication',
      record: {
        jobUrl: location.href,
        company: guessCompany(),
        title: document.title.split(/[|\-–]/)[0]?.trim() ?? document.title,
        ats: adapter.name,
        // Remember which CV actually went with this application.
        resumeId: attachedResumeId ?? undefined,
      },
    })
  })

  return { show: () => overlay.show(), fill: () => void doFill() }
}

/** Best-effort page language: the declared <html lang>, else Chrome's local detector. */
async function detectPageLanguage(): Promise<string | null> {
  const declared = document.documentElement.lang?.toLowerCase().slice(0, 2)
  if (declared) return declared
  const sample = jobPageText().slice(0, 3000)
  if (sample.length < 200 || !chrome.i18n?.detectLanguage) return null
  const res = await chrome.i18n.detectLanguage(sample)
  const top = res.languages?.[0]
  return top && top.percentage >= 60 ? top.language.toLowerCase().slice(0, 2) : null
}

// The job description for scoring: prefer the page's main content region,
// fall back to full body text. Forms/nav noise is tolerable — the model
// extracts requirements from prose.
function jobPageText(): string {
  const main =
    document.querySelector('main, article, [role=main], #content, .job-description, [class*="description" i]') ??
    document.body
  const clean = (element: Element) => {
    const clone = element.cloneNode(true) as HTMLElement
    clone.querySelectorAll('script, style, nav, header, footer, form, input, textarea, select, [contenteditable], #shortlisted-overlay-host').forEach((n) => n.remove())
    return (clone.textContent ?? '').replace(/\s+/g, ' ').trim()
  }
  const text = clean(main)
  const context = text.length > 300 ? text : clean(document.body)
  return [document.title, context].filter(Boolean).join('\n').slice(0, 16_000)
}

function guessCompany(): string {
  const host = location.hostname
  const path = location.pathname.split('/').filter(Boolean)
  if (host.includes('greenhouse.io') || host === 'jobs.lever.co' || host === 'jobs.ashbyhq.com')
    return path[0] ?? host
  if (host === 'apply.workable.com' || host === 'jobs.smartrecruiters.com') return path[0] ?? host
  return host.split('.')[0]
}

function fieldMaxLength(field: FormField): number | undefined {
  const limit = Number(field.el.getAttribute('maxlength'))
  return limit > 0 ? limit : undefined
}
