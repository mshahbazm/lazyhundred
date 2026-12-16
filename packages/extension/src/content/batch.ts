// Batch apply, on the job's page. The background opened this tab for one
// prepared application (ApplyContext); here we fill it from the plan (answers
// prepared ahead of time, the CV, the cover letter), fill the rest from the
// profile, mark what still needs the person, and watch for the site's own
// thank-you page after THEY press the site's submit.
//
// Never: a submit of ours, a programmatic submit, touching a CAPTCHA, or an
// answer that isn't in the plan, the profile or the answer bank.

import type { ApplyOutcomeInput, ApplyPlan, FormQuestion, NeedsYouReason, PlanQuestion } from '@lazyhundred/shared'
import { type ApplyContext, type FillState, type Msg, type SubmitSnapshot, sendMsg } from '../lib/messaging'
import * as store from '../lib/store'
import type { FailureInfo } from '../lib/types'
import { normalizeQuestion } from '../lib/questions'
import { type Adapter, detectAdapter } from './adapters'
import { ApplyBar } from './applyBar'
import { applyValue, attachResume, fillForm, fitsLetter, isLetterField } from './engine'
import { type FormField, collectFields, fileFieldRole, labelFor, optionsOf, questionTypeOf } from './fields'
import { selectComboboxOption } from './combobox'
import { failureText, getApplyBarContent, type tApplyBarContent } from './i18n-bridge'
import { DEMOGRAPHIC_RE, COVER_LETTER_FILE_RE, isDirectQuestion, profileValueFor } from './profileMap'
import { alreadyFilled, readFieldValue } from './read'

const FORM_WAIT_MS = 10_000
/** How long after submit before we ask the person whether it went through. */
const SUBMIT_WATCH_MS = 20_000
/** A CAPTCHA appeared after submit: the person may need a while to solve it. */
const CAPTCHA_WATCH_MS = 120_000
const NEXT_DELAY_S = 2

/** Pages that say an application went through, on any site. */
const GENERIC_SENT_TEXT =
  /thank(s| you) for (applying|your application)|application (has been |was |is )?(successfully |now )?(submitted|received|sent)|we('ve| have) received your application/i
const CLOSED_TEXT =
  /job (is )?no longer (available|open|accepting)|position (has been|is) (filled|closed)|no longer accepting applications|this job (has|is) (closed|expired)|page (was )?not found|couldn['’]t find (that|this) (page|job)/i
const NEXT_BUTTON_TEXT = /^(next|continue|next step|save (and|&) continue|proceed)$/i

/**
 * Runs the batch on this frame. The preloaded tab waits here until the
 * background makes it the apply tab.
 */
export async function runBatchPage(first: ApplyContext, adapter: Adapter): Promise<void> {
  const ctx = first.active ? first : await waitForActivation(first.itemId)
  // Answer "are you running?" for the rest of this page's life, so Resume
  // knows not to reload a page the person is half-way through.
  chrome.runtime.onMessage.addListener((msg: Msg, _sender, sendResponse) => {
    if (msg.type === 'applyActivate' && msg.ctx.itemId === ctx.itemId) sendResponse({ running: true })
  })

  const settings = await store.get('settings')
  const t = getApplyBarContent(settings.locale)
  const top = window === window.top

  // Submit was pressed and the site moved to a new page: is it the thank-you
  // page? Only if no form shows up and it stays that way for a moment.
  const sentPage = async () =>
    (await waitFor(() => looksSent(adapter, null), 4000)) &&
    (await new Promise((r) => setTimeout(r, 1500))) === undefined &&
    looksSent(adapter, null)
  if (ctx.armed && (await sentPage())) {
    const page = new BatchPage(ctx, adapter, t, null)
    page.reportSent(null)
    return
  }
  const paused = !!(await store.get('applyBatch'))?.paused

  // The form sits in an embedded ATS frame: that frame runs the batch, not this one.
  if (top && !detectAdapter(location.href) && hasAtsFrame()) return
  const root = await waitFor(() => findApplyRoot(adapter), FORM_WAIT_MS)
  if (!root) {
    // A frame without the form isn't ours to judge.
    if (!top || hasAtsFrame()) return
    const page = new BatchPage(ctx, adapter, t, null)
    // Submit was pressed and this page neither shows the form nor says thanks: ask.
    if (ctx.armed) page.askSent(null)
    else if (adapter.success?.url?.test(location.pathname) || (pageText().length < 1500 && looksSent(adapter, null))) {
      // Says thanks though we never saw the submit: only the ATS's thank-you
      // address, or thank-you words on a short page (not a job description).
      page.askSent(null, false)
    } else page.noForm()
    return
  }
  if (ctx.armed) {
    // Only the same form back (the site sent it back: nothing went through)
    // disarms. Any other form (a thank-you page offering an account) or
    // thank-you words: we ask. In a paused run we don't fill: we ask.
    if (paused || GENERIC_SENT_TEXT.test(pageText()) || !sameForm(root, ctx.plan)) {
      new BatchPage(ctx, adapter, t, root).askSent(null)
      return
    }
    await sendMsg({ type: 'applySubmitRejected', itemId: ctx.itemId }).catch(() => undefined)
  }
  // A company page's own form: the ATS frame can arrive after the page settles. Give it a moment.
  if (top && !detectAdapter(location.href)) {
    await new Promise((r) => setTimeout(r, 1000))
    if (hasAtsFrame()) return
  }
  const page = new BatchPage(ctx, adapter, t, root)
  await page.fill()
}

class BatchPage {
  private bar: ApplyBar
  private plan: ApplyPlan
  private matched = new Map<string, FormField[]>()
  /** Fields the profile filled: not "extra" answers worth banking. */
  private fromProfile = new Set<Element>()
  private resumeId: string | null = null
  private laterReason: NeedsYouReason = 'later'
  private gaps: FormField[] = []
  private filledCount = 0
  /** Fields filled with our AI's answers (source ai): outlined blue until the page is sent, so the person checks them. */
  private aiFilled: FormField[] = []
  private cvLabel: string | null = null
  private outlined = new Map<HTMLElement, string | null>()
  private done = false
  private lastMode: Parameters<ApplyBar['set']>[0] = { kind: 'filling' }

  constructor(
    private ctx: ApplyContext,
    private adapter: Adapter,
    private t: tApplyBarContent,
    private root: ParentNode | null,
  ) {
    this.plan = ctx.plan
    this.bar = new ApplyBar(t, {
      onSkip: () => this.finish({ outcome: 'skipped' }),
      onLater: () =>
        this.finish({ outcome: 'needs_you', reason: this.gaps.length && this.laterReason === 'later' ? 'gaps' : this.laterReason }),
      onSentIt: () => this.reportSent(this.snapshot()),
      onStay: () => {
        this.cancelNext?.()
        tell({ type: 'batchPause' })
      },
      onResume: () => tell({ type: 'batchResume' }),
      onSentYes: () => this.reportSent(this.asked),
      onSentNo: () => {
        tell({ type: 'applySubmitRejected', itemId: this.ctx.itemId, answeredNo: true })
        this.notSent()
      },
      onGap: (i) => this.showGap(i),
    })
    this.bar.setHeader(ctx.position, ctx.total, this.plan.company, this.plan.title)
    // Pausing from the side panel shows here; stopping removes the bar.
    let paused = false
    store.onChange('applyBatch', (batch) => {
      if (this.done) return
      if (!batch || batch.results[ctx.itemId]) {
        // Stopped, or the person answered "it was sent" in the side panel.
        this.bar.remove()
        this.clearOutlines()
        this.done = true
      } else if (this.lastMode.kind === 'ask') {
        // The question stays up (paused or not) until it's answered, here or in the side panel.
        if (this.askedArmed && !batch.submitClickedAt && batch.unsure !== ctx.itemId) this.notSent()
      } else if (batch.paused !== paused) {
        paused = batch.paused
        this.bar.set(paused ? { kind: 'paused' } : this.lastMode)
      }
    })
  }

  private setMode(mode: Parameters<ApplyBar['set']>[0]): void {
    this.lastMode = mode
    this.bar.set(mode)
  }

  // ---------- did it go through? ----------

  /** The form as it was when submit was pressed, for a "Yes, it was sent". */
  private asked: SubmitSnapshot | null = null
  /** Asked about a submit the background knows of (so its "No" from the side panel ends the question). */
  private askedArmed = true

  /** Submit was pressed and the page didn't say how it went: the person tells us. */
  askSent(snapshot: SubmitSnapshot | null, armed = true): void {
    if (this.done) return
    this.asked = snapshot
    this.askedArmed = armed
    this.clearOutlines()
    this.bar.setHint(null)
    this.setMode({ kind: 'ask' })
  }

  /** It wasn't sent: back to the form, or to "no form here". */
  private notSent(): void {
    if (this.done) return
    if (this.state && this.root && (this.root as Element).isConnected) this.refreshGaps()
    else if (this.root && (this.root as Element).isConnected) void this.fill()
    else this.noForm()
  }

  // ---------- no form ----------

  noForm(): void {
    // The site may still be on its way to the form: the next page on this host lands afresh.
    tell({ type: 'applyNoForm', itemId: this.ctx.itemId })
    if (CLOSED_TEXT.test(pageText()) || /\b404\b/.test(document.title)) {
      this.setMode({ kind: 'needsYou', message: this.t.jobClosed })
      window.setTimeout(() => this.finish({ outcome: 'failed', reason: 'job_closed' }), NEXT_DELAY_S * 1000)
      return
    }
    const login = hasVisible('input[type=password]')
    this.laterReason = login ? 'login_required' : 'later'
    this.setMode({ kind: 'needsYou', message: login ? this.t.loginWall : this.t.noForm })
  }

  // ---------- filling ----------

  /**
   * Fills the form and starts watching it. Never rejects: when the account
   * can't be read (or the background can't be reached) the bar says why and
   * the person fills it themselves, or presses Later / Skip.
   */
  async fill(): Promise<void> {
    if (this.state || this.filling) return // already filled, or filling
    this.filling = true
    this.setMode({ kind: 'filling' })
    try {
      await this.fillAndWatch()
    } catch (e) {
      this.state = null // a later try starts over
      this.setMode({ kind: 'needsYou', message: failureText(this.t, e) })
    } finally {
      this.filling = false
    }
  }

  private filling = false

  private async fillAndWatch(): Promise<void> {
    const root = this.root!
    const state = await sendMsg<FillState | { error: FailureInfo }>({ type: 'getFillState' })
    if (!state || 'error' in state) throw state?.error
    this.state = state

    // The form couldn't be read ahead of time: read it here, and let the
    // server prefill what it can from the profile and the answer bank.
    if (this.plan.formSource === 'none') {
      const res = await sendMsg<ApplyPlan | { error: string } | null>({
        type: 'applyCaptured',
        itemId: this.ctx.itemId,
        questions: fieldsToQuestions(collectFields(root)),
      }).catch(() => null)
      if (res && 'questions' in res) this.plan = res
    }

    await this.fillPass()
    this.refreshGaps()
    this.refreshHints()

    // Gaps update as the person fills them.
    let timer: number | undefined
    const recheck = () => {
      window.clearTimeout(timer)
      timer = window.setTimeout(() => {
        if (this.done || this.watching || this.lastMode.kind !== 'ready') return
        this.refreshGaps()
      }, 300)
    }
    root.addEventListener('input', recheck, true)
    root.addEventListener('change', recheck, true)
    root.addEventListener('click', recheck, true)

    // The site's own submit: a click on its button (when the browser's own
    // required-field check lets it through), or the form's own submit event
    // (Enter). A "Next" inside the form is a step, not a send.
    // The click handler goes first; the submit event that follows the same
    // click is then already handled.
    let clickedAt = 0
    document.addEventListener(
      'click',
      (ev) => {
        const btn = (ev.target as HTMLElement | null)?.closest?.(this.adapter.submitSelectors.join(','))
        if (!btn || !(root as Element).isConnected) return
        // Only the application's own button: inside the form, or in a form around it. Never a header search.
        const own = (root as Element).contains(btn) || !!btn.closest('form')?.contains(root as Node)
        if (!own || NOT_APPLY_BUTTON.test(buttonText(btn))) return
        const form = btn.closest('form') ?? (root instanceof HTMLFormElement ? root : null)
        if (form && !form.noValidate && !form.checkValidity()) return // blocked: nothing was sent
        clickedAt = Date.now()
        if (NEXT_BUTTON_TEXT.test(buttonText(btn))) {
          window.setTimeout(() => void this.nextStep(), 800)
          return
        }
        this.onSubmitClicked()
      },
      true,
    )
    document.addEventListener(
      'submit',
      (ev) => {
        const target = ev.target as Node | null
        if (!target || !(target === root || target.contains(root as Node))) return
        if (Date.now() - clickedAt < 500) return
        const submitter = (ev as SubmitEvent).submitter
        if (submitter && NEXT_BUTTON_TEXT.test(buttonText(submitter))) {
          window.setTimeout(() => void this.nextStep(), 800)
          return
        }
        this.onSubmitClicked()
      },
      true,
    )
  }

  private state: FillState | null = null
  /** Fields a pass already filled (or left alone on purpose): a later pass, for the next step of the form, skips them. */
  private handled = new Set<Element>()
  private coverToggled = false

  /** Fills every field not handled yet: the plan's answers, the cover letter, the profile and saved answers, the CV. */
  private async fillPass(): Promise<void> {
    const root = this.root!
    const state = this.state!
    const fields = collectFields(root).filter((f) => !this.handled.has(f.el))
    if (!fields.length) return

    const asksLetter = (q: PlanQuestion) => q.role === 'cover_letter' || COVER_LETTER_FILE_RE.test(q.label)
    // An explicit application draft wins, even if intentionally left blank.
    // When the page reveals a new question, fall back to the Free profile.
    const letter = this.plan.coverLetter ?? (!state.pro && !this.plan.questions.some((q) => asksLetter(q) && q.type !== 'file')
      ? state.profile.coverLetter : null)

    // 1) The plan's answers (agent, bank, profile), by the ATS's own field ids.
    // Demographic questions stay with the person: nothing below may fill them.
    for (const q of this.plan.questions) {
      if (q.demographic) for (const f of matchFields(q, fields)) for (const el of f.radioGroup ?? [f.el]) this.handled.add(el)
      if (q.demographic || q.type === 'file') continue
      const targets = matchFields(q, fields)
      if (!targets.length) continue
      this.matched.set(q.id, targets)
      // Never over what the field holds already (the person's own edit, or a form the site sent back).
      if (targets.some(alreadyFilled)) continue
      let value = q.answer?.value ?? (asksLetter(q) ? letter : null)
      // The ATS may put a pay period or currency in the description alone.
      // Don't let a later, label-only pass lose that restriction.
      const field = targets[0]
      const wording = [q.label, q.description, field.label].filter(Boolean).join(' ')
      if (isDirectQuestion(wording) && !asksLetter(q)) {
        for (const target of targets) this.handled.add(target.el)
        if (!q.answer || q.answer.source === 'profile' || q.answer.source === 'ai') {
          value = profileValueFor(wording, state.profile, field.kind) ?? null
          const max = field.el.getAttribute('maxlength')
          if (value && ((max != null && value.length > Number(max)) || (q.maxLength != null && value.length > q.maxLength))) continue
        }
      }
      if (asksLetter(q) && typeof value === 'string' && !fitsLetter(targets[0], value)) continue
      if (value == null || (Array.isArray(value) && !value.length)) continue
      if (await applyPlanValue(targets, value)) {
        this.filledCount++
        if (q.answer?.source === 'ai') this.aiFilled.push(targets[0])
      }
    }
    // A cover-letter box the plan didn't name: the prepared letter goes in it.
    // Cover-letter FILES are never attached. Greenhouse keeps its text box
    // behind an "Enter manually" toggle (a plain button, not a submit).
    if (letter) {
      const toggle = (root as Element).querySelector?.<HTMLButtonElement>('button[type=button][data-testid="cover_letter-text"]')
      if (toggle && !this.coverToggled) {
        this.coverToggled = true
        toggle.click()
        await new Promise((r) => setTimeout(r, 300))
      }
      for (const f of collectFields(root)) {
        if (this.handled.has(f.el)) continue
        if (isLetterField(f) && fitsLetter(f, letter)) {
          if (await applyValue(f, letter)) {
            this.fromProfile.add(f.el)
            this.filledCount++
          }
        }
      }
    }

    // 2) Everything else the profile and saved answers know (skips filled and handled fields).
    const rest = await fillForm(this.adapter, state, root, this.handled)
    this.filledCount += rest.filled.length
    for (const f of rest.filled) {
      if (f.source === 'profile') this.fromProfile.add(f.field.el)
      if (f.bankAnswerId) tell({ type: 'markAnswerUsed', answerId: f.bankAnswerId, jobUrl: location.href })
    }

    // 3) The CV: the one the plan chose, else the default.
    const chosen =
      (this.plan.resume && state.resumes.find((r) => r.id === this.plan.resume!.id)) ||
      state.resumes.find((r) => r.isDefault) ||
      state.resumes[0]
    const cvFields = rest.resumeFields.filter((f) => !(f.el as HTMLInputElement).files?.length)
    if (chosen && cvFields.length) {
      // Not read (the background failed or can't be reached): the CV field stays a gap for the person.
      const data = await sendMsg<{ base64: string; fileName: string } | { error: FailureInfo } | null>({
        type: 'getResumeData',
        resumeId: chosen.id,
      }).catch(() => null)
      if (data && !('error' in data)) {
        let ok = false
        for (const f of cvFields) if (attachResume(f, data.base64, data.fileName)) ok = true
        if (ok) {
          this.resumeId = chosen.id
          this.cvLabel = chosen.label
        }
      }
    }

    for (const f of collectFields(root)) for (const el of f.radioGroup ?? [f.el]) this.handled.add(el)
  }

  /** The form moved to its next step on the same page: fill what's new, and wait for the real submit. */
  private stepping = false
  private async nextStep(): Promise<void> {
    if (this.done || this.stepping || !this.root || !(this.root as Element).isConnected) return
    this.stepping = true
    try {
      await this.fillPass()
      this.refreshGaps()
      this.refreshHints()
    } catch (e) {
      console.warn('[shortlisted] batch: next step:', e)
    } finally {
      this.stepping = false
    }
  }

  /** The fields on the page right now. */
  private fieldEls(): Set<Element> {
    return new Set(this.root ? collectFields(this.root).map((f) => f.el) : [])
  }

  private refreshGaps(): void {
    const root = this.root!
    this.clearOutlines()
    const boxGroups = new Set<string>()
    this.gaps = collectFields(root).filter((f) => {
      if (!f.required) return false
      // A group of checkboxes is one question: a gap only when none is ticked.
      const name = (f.el as HTMLInputElement).name
      if (f.kind === 'checkbox' && name) {
        if (boxGroups.has(name)) return false
        boxGroups.add(name)
        const group = [...root.querySelectorAll<HTMLInputElement>(`input[type=checkbox][name="${CSS.escape(name)}"]`)]
        if (group.length > 1) return !group.some((b) => b.checked)
      }
      if (f.kind === 'file') {
        const role = fileFieldRole(f.el as HTMLInputElement, f.label)
        return role === 'resume' && !this.cvLabel && !(f.el as HTMLInputElement).files?.length
      }
      return !readFieldValue(f)
    })
    for (const f of this.gaps) this.outline(f)
    // Our AI's answers still on the page (the person may have cleared one).
    const ai = this.aiFilled.filter((f) => f.el.isConnected && readFieldValue(f))
    for (const f of ai) this.outline(f, '#0b63e5')
    this.setMode({ kind: 'ready', filled: this.filledCount, ai: ai.length, gaps: this.gaps.map((f) => f.label || f.el.name), cv: this.cvLabel })
  }

  private refreshHints(): void {
    if (visibleCaptcha()) {
      this.bar.setHint(this.t.captcha)
      return
    }
    if (looksMultiPage(this.adapter)) {
      this.laterReason = 'multi_page'
      this.bar.setHint(this.t.multiPage)
      return
    }
    this.bar.setHint(null)
  }

  // ---------- highlighting ----------

  private outlineTarget(f: FormField): HTMLElement {
    if (f.kind === 'radio' || f.kind === 'checkbox') return (f.el.closest('fieldset, li, div') as HTMLElement) ?? f.el
    if (f.kind === 'combobox') return (f.el.closest('[class*="container" i], [class*="select" i]') as HTMLElement) ?? f.el
    return f.el
  }

  /** Amber: needs the person. Blue: our AI wrote it, check it. */
  private outline(f: FormField, color = '#d97706'): void {
    const el = this.outlineTarget(f)
    if (!this.outlined.has(el)) this.outlined.set(el, el.getAttribute('style'))
    el.style.setProperty('outline', `2px solid ${color}`, 'important')
    el.style.setProperty('outline-offset', '2px', 'important')
  }

  private clearOutlines(): void {
    for (const [el, prev] of this.outlined) {
      if (prev === null) el.removeAttribute('style')
      else el.setAttribute('style', prev)
    }
    this.outlined.clear()
  }

  private showGap(i: number): void {
    const f = this.gaps[i]
    if (!f) return
    const el = this.outlineTarget(f)
    el.scrollIntoView({ behavior: 'smooth', block: 'center' })
    if (f.kind !== 'file' && f.kind !== 'radio' && f.kind !== 'checkbox') f.el.focus({ preventScroll: true })
  }

  // ---------- after the person presses the site's submit ----------

  private watching = false

  /** Typing in the form while watching starts the clock again (listeners are added once). */
  private activeWatch: (() => void) | null = null
  private activityHooked = false
  /** A submit click while already watching starts the clock again. */
  private restartWatch: (() => void) | null = null

  private onSubmitClicked(): void {
    if (this.done) return
    if (this.watching) {
      this.restartWatch?.()
      return
    }
    this.watching = true
    let snapshot = this.snapshot()
    tell({ type: 'applySubmitClicked', itemId: this.ctx.itemId, snapshot })
    const before = this.lastMode
    this.bar.set({ kind: 'waiting' })
    let started = Date.now()
    let focusHeldSince: number | undefined // focus sitting in a field with no typing (cleared by any input)
    // The person is still working in the form (an emailed security code, a new step): the clock starts over.
    const scope: ParentNode | null = this.root ? ((this.root as Element).closest?.('form') ?? this.root) : null
    this.activeWatch = () => {
      started = Date.now()
      focusHeldSince = undefined
    }
    if (scope && !this.activityHooked) {
      this.activityHooked = true
      for (const type of ['input', 'change', 'focusin']) {
        scope.addEventListener(type, () => this.watching && this.activeWatch?.(), true)
      }
    }
    // Pressed again: the clock starts over, and what the form holds now replaces the stored snapshot.
    this.restartWatch = () => {
      started = Date.now()
      snapshot = this.snapshot()
      tell({ type: 'applySubmitClicked', itemId: this.ctx.itemId, snapshot })
    }
    // The page is leaving (an old-style form post): the send is under way; never disarm now.
    let navigating = false
    const leaving = () => (navigating = true)
    window.addEventListener('beforeunload', leaving)
    window.addEventListener('pagehide', leaving)
    const invalidBefore = this.root ? countInvalid(this.root) : 0
    let limit = SUBMIT_WATCH_MS
    const disarm = () => tell({ type: 'applySubmitRejected', itemId: this.ctx.itemId })
    const fieldsAtClick = this.fieldEls()
    const tick = () => {
      if (this.done) return
      if (looksSent(this.adapter, this.root)) {
        this.watching = false
        this.reportSent(snapshot)
        return
      }
      // New fields in the form: maybe a step, maybe not. Fill them, stay
      // armed, and keep watching.
      if (this.root && (this.root as Element).isConnected && [...this.fieldEls()].some((el) => !fieldsAtClick.has(el))) {
        void this.nextStep().then(() => this.watching && this.bar.set({ kind: 'waiting' }))
        for (const el of this.fieldEls()) fieldsAtClick.add(el)
        started = Date.now() // the person has a new step to fill
      }
      const elapsed = Date.now() - started
      if (visibleCaptcha()) {
        // Never touched: the person solves it, and the site goes on by itself.
        this.bar.setHint(this.t.captcha)
        limit = CAPTCHA_WATCH_MS
      }
      // The site marked more fields wrong than before the click.
      const present = !!this.root && (this.root as Element).isConnected
      const invalid = present ? countInvalid(this.root!) : 0
      const rejected = !navigating && elapsed > 1500 && invalid > invalidBefore
      if (rejected) {
        this.watching = false
        disarm()
        this.lastMode = before
        this.refreshGaps()
        this.bar.setHint(this.t.notAccepted)
        for (const el of this.root!.querySelectorAll<HTMLElement>('[aria-invalid="true"]')) {
          if (!this.outlined.has(el)) this.outlined.set(el, el.getAttribute('style'))
          el.style.setProperty('outline', '2px solid #d97706', 'important')
        }
        return
      }
      // No thank-you page seen and no sign it was refused: never decided by a
      // timer. The person says. (Leaving, or a busy submit: the send may still
      // be going, so wait longer first.)
      // Never ask while the person is in one of the form's fields (focus left on the submit button doesn't count),
      // but idle focus alone holds the question off for CAPTCHA_WATCH_MS at most (Enter leaves focus in a field).
      if (elapsed > limit && present && scope && typingIn(scope) && Date.now() - (focusHeldSince ??= Date.now()) < CAPTCHA_WATCH_MS) {
        started = Date.now()
      } else if (elapsed > limit) {
        const busy = navigating || (present && hasBusySubmit(this.adapter, this.root!))
        if (busy && limit < CAPTCHA_WATCH_MS) {
          limit = CAPTCHA_WATCH_MS
          window.setTimeout(tick, 500)
          return
        }
        this.watching = false
        this.askSent(snapshot)
        return
      }
      window.setTimeout(tick, 500)
    }
    window.setTimeout(tick, 500)
  }

  /** What the form holds now: the plan's questions by id, plus answers to questions the plan didn't have. */
  snapshot(): SubmitSnapshot {
    const root = this.root
    if (!root) return { answers: [], extra: [], resumeId: this.resumeId }
    const fields = collectFields(root)
    const answers: SubmitSnapshot['answers'] = []
    const claimed = new Set<Element>()
    for (const q of this.plan.questions) {
      const live = this.matched.get(q.id)?.filter((f) => f.el.isConnected) ?? []
      const targets = live.length ? live : matchFields(q, fields)
      // Claimed even when not sent: a demographic answer must never come back as an "extra".
      for (const f of targets) for (const el of f.radioGroup ?? [f.el]) claimed.add(el)
      if (q.demographic || q.type === 'file') continue
      const value = readQuestionValue(q, targets)
      if (Array.isArray(value) ? value.length : value) {
        answers.push({
          questionId: q.id.slice(0, 300),
          value: Array.isArray(value) ? value.slice(0, 100).map((v) => v.slice(0, 500)) : value.slice(0, 20_000),
        })
      }
    }
    const extra: SubmitSnapshot['extra'] = []
    for (const f of fields) {
      if (claimed.has(f.el) || this.fromProfile.has(f.el)) continue
      if (f.kind === 'file' || f.kind === 'checkbox') continue
      if (f.label.length <= 4 || DEMOGRAPHIC_RE.test(f.label)) continue
      const value = readFieldValue(f)
      if (value) extra.push({ question: f.label.slice(0, 2000), value: value.slice(0, 20_000) })
    }
    return { answers: answers.slice(0, 200), extra: extra.slice(0, 100), resumeId: this.resumeId }
  }

  private cancelNext: (() => void) | null = null

  /** The application went through: tell the background, then move on unless the person says Stay. */
  reportSent(snapshot: SubmitSnapshot | null): void {
    if (this.done) return
    this.done = true
    this.clearOutlines()
    this.bar.setHint(null)
    const outcome: ApplyOutcomeInput = {
      outcome: 'submitted',
      answers: snapshot?.answers ?? [],
      extra: snapshot?.extra ?? [],
      resumeId: snapshot?.resumeId ?? null,
    }
    void record(outcome, this.ctx.itemId).then((res) => {
      if (!res?.error) this.countDown()
      else {
        // The API didn't take it: the run is paused and Resume retries it first.
        this.bar.set({ kind: 'paused' })
        this.bar.setHint(this.t.saveFailed)
      }
    })
  }

  private countDown(): void {
    let seconds = NEXT_DELAY_S
    this.bar.set({ kind: 'sent', seconds })
    const timer = window.setInterval(() => {
      seconds--
      if (seconds > 0) {
        this.bar.set({ kind: 'sent', seconds })
        return
      }
      window.clearInterval(timer)
      tell({ type: 'applyNext', itemId: this.ctx.itemId })
      this.bar.remove() // the last job: nothing comes next, the thank-you page stays
    }, 1000)
    this.cancelNext = () => {
      window.clearInterval(timer)
      this.bar.remove()
    }
  }

  /** Skip / Later / closed: the background records it and opens the next job. */
  private finish(outcome: ApplyOutcomeInput): void {
    if (this.done) return
    this.done = true
    this.clearOutlines()
    void record(outcome, this.ctx.itemId).then((res) => {
      if (!res?.error) {
        this.bar.remove()
        return
      }
      // The API didn't take it: the run is paused and Resume retries it first.
      this.bar.set({ kind: 'paused' })
      this.bar.setHint(this.t.recordFailed)
    })
  }
}

// ---------- talking to the background ----------

/** Tells the background something no answer is needed for. A lost message (the extension reloaded) is logged, never thrown. */
function tell(msg: Msg): void {
  sendMsg(msg).catch((e) => console.warn('[shortlisted] batch:', e))
}

/** Records the job's outcome; a message that can't reach the background is a failed save, so the bar says so. */
function record(outcome: ApplyOutcomeInput, itemId: string): Promise<{ ok?: true; error?: string }> {
  return sendMsg<{ ok?: true; error?: string } | undefined>({ type: 'applyOutcome', itemId, outcome }).then(
    (res) => res ?? {},
    () => ({ error: 'UNREACHABLE' }),
  )
}

// ---------- waiting ----------

function waitForActivation(itemId: string): Promise<ApplyContext> {
  return new Promise((resolve) => {
    let settled = false
    const done = (ctx: ApplyContext) => {
      if (settled) return
      settled = true
      chrome.runtime.onMessage.removeListener(listener)
      document.removeEventListener('visibilitychange', onVisible)
      resolve(ctx)
    }
    const listener = (msg: Msg, _sender: chrome.runtime.MessageSender, sendResponse: (r: unknown) => void) => {
      if (msg.type !== 'applyActivate' || msg.ctx.itemId !== itemId) return
      sendResponse({ running: true }) // this page takes it from here: no reload needed
      done(msg.ctx)
    }
    // The activation message can land before this listener exists; the tab
    // becoming visible is the backstop: ask again.
    const ask = () =>
      void sendMsg<ApplyContext | null>({ type: 'applyContext' })
        .then((ctx) => ctx?.active && ctx.itemId === itemId && done(ctx))
        .catch(() => undefined)
    const onVisible = () => document.visibilityState === 'visible' && ask()
    chrome.runtime.onMessage.addListener(listener)
    document.addEventListener('visibilitychange', onVisible)
    ask()
  })
}

/** Polls `test` until it returns something truthy or time runs out. */
async function waitFor<T>(test: () => T | null | false | undefined, ms: number): Promise<T | null> {
  const end = Date.now() + ms
  for (;;) {
    const v = test()
    if (v) return v
    if (Date.now() > end) return null
    await new Promise((r) => setTimeout(r, 300))
  }
}

// ---------- reading the page ----------

const visibleFieldCount = (root: ParentNode) => collectFields(root).filter((f) => f.kind !== 'file').length

/** The application form: the adapter's own root, else the biggest form on the page. Never a search box. */
function findApplyRoot(adapter: Adapter): ParentNode | null {
  for (const sel of adapter.formRoots) {
    const el = document.querySelector(sel)
    if (el && visibleFieldCount(el) >= 2) return el
  }
  let best: Element | null = null
  let most = 0
  for (const form of document.querySelectorAll('form')) {
    const n = visibleFieldCount(form)
    if (n > most) {
      most = n
      best = form
    }
  }
  return best && most >= 3 ? best : null
}

function pageText(): string {
  return (document.body?.innerText ?? '').slice(0, 30_000)
}

/**
 * The site says the application went through: its thank-you URL or words, with
 * no application form and no submit button left on the page (a review step
 * with only a Submit is not a thank-you page). Any site: the words are needed.
 */
function looksSent(adapter: Adapter, root: ParentNode | null): boolean {
  if (adapter.success?.url?.test(location.pathname)) return true
  if (hasVisibleSubmit(adapter)) return false
  const formGone = (!root || !(root as Element).isConnected || visibleFieldCount(root) === 0) && !findApplyRoot(adapter)
  if (!formGone) return false
  const text = pageText()
  return !!adapter.success?.text?.test(text) || GENERIC_SENT_TEXT.test(text)
}

/** Buttons that aren't an application's submit, even if the site makes them type=submit. */
const NOT_APPLY_BUTTON = /subscribe|sign ?up|newsletter|search|log ?in|sign ?in/i

function hasVisibleSubmit(adapter: Adapter): boolean {
  return [...document.querySelectorAll<HTMLElement>(adapter.submitSelectors.join(','))].some(
    (b) => b.offsetWidth > 0 && b.offsetHeight > 0 && !NOT_APPLY_BUTTON.test(buttonText(b)),
  )
}

/** The form's own submit is visible but can't be pressed (disabled, a spinner): a send may be under way. */
function hasBusySubmit(adapter: Adapter, root: ParentNode): boolean {
  const scope = (root as Element).closest?.('form') ?? root
  return [...scope.querySelectorAll<HTMLElement>(adapter.submitSelectors.join(','))].some(
    (b) =>
      b.offsetWidth > 0 &&
      b.offsetHeight > 0 &&
      !NOT_APPLY_BUTTON.test(buttonText(b)) &&
      ((b as HTMLButtonElement).disabled || b.getAttribute('aria-disabled') === 'true' || b.getAttribute('aria-busy') === 'true'),
  )
}

function buttonText(b: Element): string {
  return (b.textContent || (b as HTMLInputElement).value || '').replace(/\s+/g, ' ').trim()
}

/** Focus is in one of the form's fields (not on a button). */
function typingIn(scope: ParentNode): boolean {
  const el = document.activeElement as HTMLElement | null
  if (!el || !(scope as Node).contains(el)) return false
  if (!(el.offsetWidth > 0 || el.offsetHeight > 0)) return false // a hidden form keeps focus on a field nobody sees
  if (el instanceof HTMLInputElement) return !['submit', 'button', 'reset', 'image', 'hidden'].includes(el.type)
  return el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement || el.isContentEditable || el.getAttribute('role') === 'combobox'
}

function hasVisible(selector: string): boolean {
  for (const el of document.querySelectorAll<HTMLElement>(selector)) {
    if (el.offsetWidth > 0 && el.offsetHeight > 0) return true
  }
  return false
}

/** A visible CAPTCHA widget (an invisible reCAPTCHA badge doesn't count). */
function visibleCaptcha(): boolean {
  for (const f of document.querySelectorAll<HTMLIFrameElement>('iframe')) {
    const src = f.src || ''
    if (!/recaptcha|hcaptcha|challenges\.cloudflare\.com|turnstile|arkoselabs|funcaptcha/i.test(src)) continue
    if (/size=invisible/.test(src)) continue
    if (f.offsetWidth > 30 && f.offsetHeight > 30) return true
  }
  return false
}

/** The form goes on over several pages: a visible Next and no visible submit. */
function looksMultiPage(adapter: Adapter): boolean {
  const submit = [...document.querySelectorAll<HTMLElement>(adapter.submitSelectors.join(','))].some(
    (b) => b.offsetWidth > 0 && !NEXT_BUTTON_TEXT.test((b.textContent ?? '').trim()),
  )
  if (submit) return false
  return [...document.querySelectorAll<HTMLElement>('button, [role=button], input[type=button]')].some(
    (b) => b.offsetWidth > 0 && NEXT_BUTTON_TEXT.test((b.textContent || (b as HTMLInputElement).value || '').trim()),
  )
}

function countInvalid(root: ParentNode): number {
  return [...root.querySelectorAll<HTMLElement>('[aria-invalid="true"]')].filter((el) => el.offsetWidth > 0 || el.offsetHeight > 0)
    .length
}

/**
 * The form on this new page is the one submit was pressed on: it has the
 * plan's questions (by the ATS's field ids). A form sharing none isn't.
 */
function sameForm(root: ParentNode, plan: ApplyPlan): boolean {
  const fields = collectFields(root)
  const ids = plan.questions.filter((q) => !q.id.startsWith('label:') && q.type !== 'file')
  if (!ids.length) return plan.questions.some((q) => matchFields(q, fields).length > 0)
  const found = ids.filter((q) => matchFields(q, fields).length > 0).length
  return found >= Math.min(2, ids.length)
}

/** An embedded application form from an ATS we know (Greenhouse's iframe on a company site). */
function hasAtsFrame(): boolean {
  return [...document.querySelectorAll<HTMLIFrameElement>('iframe[src]')].some((f) => !!detectAdapter(f.src))
}

// ---------- plan questions ↔ fields ----------

const stripBrackets = (s: string) => s.replace(/\[\]$/, '')
const squash = (s: string) => s.toLowerCase().replace(/\s+/g, ' ').trim()

/** The fields on the page for one question: by the ATS's field name/id, else by its label. */
function matchFields(q: PlanQuestion, fields: FormField[]): FormField[] {
  const id = stripBrackets(q.id)
  const named = (el: Element) =>
    ((el as HTMLInputElement).name && stripBrackets((el as HTMLInputElement).name) === id) || (el.id && stripBrackets(el.id) === id)
  if (!q.id.startsWith('label:')) {
    const byId = fields.filter((f) => named(f.el) || f.radioGroup?.some(named))
    // Checkboxes for a multi-choice question all share its name, so they all come back.
    if (byId.length) return byId
  }
  const want = normalizeQuestion(q.label)
  if (want.length < 3) return []
  // Same wording, or a long question the page's label begins with ("Name" must not match "Name of your school").
  const fits = (label: string) => label === want || (want.length >= 12 && label.startsWith(want))
  const byLabel =
    fields.find((f) => f.kind !== 'checkbox' && normalizeQuestion(f.label) === want) ??
    fields.find((f) => f.kind !== 'checkbox' && fits(normalizeQuestion(f.label)))
  return byLabel ? [byLabel] : []
}

/** Puts one prepared answer into its field(s). Option answers are exact option labels. */
async function applyPlanValue(targets: FormField[], value: string | string[]): Promise<boolean> {
  const boxes = targets.filter((f) => f.kind === 'checkbox')
  if (boxes.length > 1 || (Array.isArray(value) && boxes.length)) {
    const wanted = (Array.isArray(value) ? value : [value]).map(squash)
    let any = false
    for (const f of boxes) {
      const el = f.el as HTMLInputElement
      const label = squash(labelFor(el) || el.value)
      const want = wanted.includes(label) || wanted.includes(squash(el.value))
      if (el.checked !== want) el.click()
      if (want) any = true
    }
    return any
  }
  const target = targets[0]
  if (Array.isArray(value)) {
    if (target.el instanceof HTMLSelectElement && target.el.multiple) {
      const wanted = value.map(squash)
      for (const o of target.el.options) o.selected = wanted.includes(squash(o.textContent ?? '')) || wanted.includes(squash(o.value))
      target.el.dispatchEvent(new Event('change', { bubbles: true }))
      return true
    }
    if (target.kind === 'combobox') {
      let any = false
      for (const v of value) if (await selectComboboxOption(target.el, v)) any = true
      return any
    }
    return value.length ? applyValue(target, value[0]) : false
  }
  return applyValue(target, value)
}

function readQuestionValue(q: PlanQuestion, targets: FormField[]): string | string[] {
  const boxes = targets.filter((f) => f.kind === 'checkbox')
  if (q.type === 'multiselect' && boxes.length) {
    return boxes.filter((f) => (f.el as HTMLInputElement).checked).map((f) => labelFor(f.el) || f.el.value)
  }
  if (q.type === 'multiselect' && targets[0]?.el instanceof HTMLSelectElement && targets[0].el.multiple) {
    return [...targets[0].el.selectedOptions].map((o) => o.textContent?.trim() || o.value)
  }
  return targets[0] ? readFieldValue(targets[0]) : ''
}

/** The page's fields as questions, for a form we couldn't read ahead of time. */
function fieldsToQuestions(fields: FormField[]): FormQuestion[] {
  const out: FormQuestion[] = []
  const seen = new Set<string>()
  const boxGroups = new Map<string, FormField[]>()
  for (const f of fields) {
    const name = (f.el as HTMLInputElement).name
    if (f.kind === 'checkbox' && name) boxGroups.set(name, [...(boxGroups.get(name) ?? []), f])
  }
  for (const f of fields) {
    const name = stripBrackets((f.el as HTMLInputElement).name || '')
    const group = f.kind === 'checkbox' && (f.el as HTMLInputElement).name ? boxGroups.get((f.el as HTMLInputElement).name)! : null
    const multi = !!group && group.length > 1
    if (multi && group![0] !== f) continue
    const label = multi ? groupLabel(f.el) || name : f.label
    if (!label && !name) continue
    const id = (name || f.el.id || `label:${normalizeQuestion(label)}`).slice(0, 300)
    if (seen.has(id)) continue
    seen.add(id)
    const options = multi
      ? group!.map((b) => labelFor(b.el) || b.el.value)
      : f.kind === 'checkbox'
        ? null
        : (optionsOf(f) ?? null)
    const role =
      f.kind === 'file'
        ? (({ resume: 'resume', 'cover-letter': 'cover_letter', unknown: null }) as const)[fileFieldRole(f.el as HTMLInputElement, label)]
        : f.kind === 'email'
          ? 'email'
          : f.kind === 'tel'
            ? 'phone'
            : null
    const maxLength = Number(f.el.getAttribute('maxlength'))
    out.push({
      id,
      label: label.slice(0, 2000),
      description: null,
      type: multi ? 'multiselect' : questionTypeOf(f),
      required: multi ? group!.some((b) => b.required) : f.required,
      options: options?.length ? options.slice(0, 500).map((o) => ({ label: o.slice(0, 500), value: o.slice(0, 500) })) : null,
      maxLength: maxLength > 0 ? maxLength : null,
      role,
      demographic: DEMOGRAPHIC_RE.test(label),
    })
    if (out.length >= 150) break
  }
  return out
}

/** A checkbox group's question: its fieldset's legend. */
function groupLabel(el: Element): string {
  const legend = el.closest('fieldset')?.querySelector('legend')
  return legend?.textContent?.replace(/\s+/g, ' ').trim().slice(0, 300) ?? ''
}
