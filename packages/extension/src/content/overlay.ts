// On-page panel: fill button, results, inline answering of unknown questions.
// Rendered in a shadow root so host-page CSS can't touch it.

import { legalLinks } from '../lib/legal'
import { APPLICATION_DIALOG } from './adapters'
import { positionPanel } from './panelPosition'
import { brandMark, menuCaret, panelIcon } from './icons'
import { FormField, flashField, optionsOf } from './fields'
import { FillResult } from './engine'
import { FIT_COLORS, FitBand, fitBand, fitPercent } from '../lib/fitBands'
import type { tMerged } from '../i18n/content'

export type tOverlayContent = tMerged<'overlay'>

export interface OverlayCallbacks {
  onFill: () => void
  onAnswer: (field: FormField, answer: string) => void
  onPickResume: (resumeId: string) => void
  onUploadResume: (file: File) => void
  onScoreFit: () => void
  /** Caret next to the fill button — the CV choice menu. */
  onFillMenu: () => void
  onPickCv: (resumeId: string) => void
  onTailor: (templateId: string, note: string) => void
  /** "Update profile" on the fit report → side panel, Profile tab, note box. */
  onUpdateProfile: () => void
  /** Open the currently attached CV in a new tab. */
  onPreviewCv: () => void
}

export interface QuickFitDisplay {
  score: number
  verdict: string
  strengths: string[]
  gaps: string[]
}

const CSS = `
  :host { all: initial; }
  :host([hidden]) { display:none !important; }
  * { box-sizing: border-box; font-family: -apple-system, system-ui, sans-serif; }
  .panel {
    position: fixed; bottom: 18px; right: 18px; z-index: 2147483646;
    width: min(340px, calc(100vw - 36px)); max-height: 75vh; display: flex; flex-direction: column; overflow: hidden;
    background: #ffffff; color: #0a1633; border: 1px solid #e3e9f4;
    border-radius: 18px; box-shadow: 0 1px 2px rgba(10,22,51,.05), 0 8px 24px -12px rgba(10,22,51,.14);
    font-size: 13px; line-height: 1.5;
  }
  .head { display:flex; align-items:center; flex:none; gap:2px; padding:5px 7px; }
  .brand { display:flex; flex:1; min-width:0; align-items:center; gap:7px; padding:4px 0;
    user-select:none; touch-action:none; cursor:grab; border-radius:6px; }
  .brand:active { cursor:grabbing; }
  .brand > svg:first-child { color:#8a94a9; }
  .brandMark { display:block; width:20px; height:20px; }
  .head b { font-size:13px; font-weight:650; overflow:hidden; text-overflow:ellipsis; }
  .head button { display:grid; place-items:center; width:28px; height:28px; padding:0; cursor:pointer;
    border:none; border-radius:8px; background:none; color:#5d6982; }
  .head button:hover { background:#edf2f8; color:#0a1633; }
  .head :focus-visible, .privacy a:focus-visible { outline:2px solid #0b63e5; outline-offset:1px; }
  .panel.collapsed { width:min(228px, calc(100vw - 36px)); }
  .actions { flex:none; padding:2px 12px 10px; border-bottom:1px solid #e3e9f4; position:relative; }
  .actions:has(+ .body .privacy) { border-bottom:0; padding-bottom:7px; }
  .body:has(.privacy) { padding:0 12px 10px; }
  .privacy { display:flex; flex-wrap:wrap; align-items:center; justify-content:center;
    column-gap:8px; color:#8290a8; font-size:11.5px; }
  .privacy a { color:#5d6982; text-decoration:none; border-radius:2px; }
  .privacy a:hover, .privacy a:focus-visible { color:#0959c9; text-decoration:underline; text-underline-offset:2px; }
  .actions:empty { display: none; }
  .fillRow { display: flex; gap: 6px; }
  .fillRow .fillBtn { flex: 1; }
  .caretBtn { flex: none; width: 36px; border: none; border-radius: 10px; background: #0b63e5;
    color: #fff; cursor: pointer; display: flex; align-items: center; justify-content: center; }
  .caretBtn:hover { background: #0850bd; }
  .caretBtn svg { transition: transform 0.15s ease; }
  .caretBtn.open svg { transform: rotate(180deg); }
  .fillMenu {
    margin-top: 8px; background: #fff; border: 1px solid #e3e9f4; border-radius: 10px;
    padding: 4px; max-height: 260px; overflow-y: auto;
  }
  .fillMenu .mi { display: flex; align-items: baseline; width: 100%; text-align: left; border: none;
    background: none; padding: 8px 9px; border-radius: 7px; font-size: 12.5px; color: #0a1633;
    cursor: pointer; font-family: inherit; }
  .fillMenu .mi:hover { background: #f5f7fb; }
  .fillMenu .mi .mark { color: #8a94a9; font-size: 11px; margin-left: auto; padding-left: 8px; }
  .fillMenu .mi.tailor { color: #0b63e5; font-weight: 600; }
  .fillMenu .sep { height: 1px; background: #e3e9f4; margin: 4px 5px; }
  .tailorWrap { display: flex; flex-direction: column; gap: 6px; padding: 4px 9px 8px; }
  .tailorWrap input[type='text'] { width: 100%; border: 1px solid #e3e9f4; border-radius: 6px;
    padding: 6px 8px; font-size: 12px; font-family: inherit; }
  .tailorWrap input[type='text']:focus { outline: none; border-color: #0b63e5; }
  .tailorRow { display: flex; gap: 6px; align-items: center; }
  .tailorRow select { flex: 1; min-width: 0; }
  .tailorRow .go { flex: none; border: none; border-radius: 6px; background: #0b63e5; color: #fff;
    font-weight: 600; font-size: 12px; padding: 6px 10px; cursor: pointer; font-family: inherit; }
  .body { padding: 12px; overflow-y: auto; min-height: 0; }
  .body > :first-child { margin-top: 0; }
  .fillBtn { width: 100%; padding: 9px 0; border: none; border-radius: 10px;
    background: #0b63e5; color: #fff; font-weight: 600; font-size: 13px; cursor: pointer; }
  .fillBtn:hover { background: #0850bd; }
  .stat { margin: 12px 0 4px; color: #5d6982; font-size: 12px; }
  .item { padding: 8px 9px; margin: 6px 0; border-radius: 10px; background: #f5f7fb; border: 1px solid #e3e9f4; }
  .item.review { border-color: #f1e2c3; background: #fcf3e3; }
  .item.unknown { border-color: #c9dcfa; background: #f5f9ff; }
  .q { color:#0a1633; margin-bottom: 5px; font-weight: 550; }
  .src { color:#8a94a9; font-size: 11px; }
  textarea { width:100%; min-height: 52px; border-radius:6px; border:1px solid #e3e9f4;
    background:#fff; color:#0a1633; padding:6px 8px; font-size:12.5px; resize: vertical; }
  textarea:focus { outline: none; border-color: #0b63e5; }
  .save { margin-top:6px; padding: 5px 12px; border:none; border-radius:6px;
    background: #0b63e5; color:#fff; font-weight:600; cursor:pointer; font-size:12px; }
  .save:disabled { opacity: 0.5; }
  .resumeRow { display:flex; gap:6px; align-items:center; margin-top:6px; }
  .pvLink { border:none; background:none; color:#0b63e5; font-size:12px; font-weight:600;
    cursor:pointer; padding:6px 2px 0; font-family:inherit; }
  .pvLink:hover { color:#0850bd; }
  select { flex:1; background:#fff; color:#0a1633; border:1px solid #e3e9f4; border-radius:6px; padding:5px; }
  .item select { width:100%; font-size:12.5px; padding:6px 8px; }
  .item select:focus { outline:none; border-color:#0b63e5; }
  .note { color:#5d6982; font-size:11.5px; margin-top:10px; }
  .collapsed .body, .collapsed .actions, .collapsed .langnote { display:none; }
  .panel:not(.pro) .scoreBtn { display: none; }
  .scoreBtn { width: 100%; margin-top: 8px; padding: 8px 0; border: 1px solid #e3e9f4; border-radius: 10px;
    background: #fff; color: #0a1633; font-weight: 600; font-size: 12.5px; cursor: pointer; }
  .scoreBtn:hover { background: #f5f7fb; }
  .scoreBtn:disabled { opacity: 0.5; cursor: default; }
  .fitScore { border-radius: 10px; padding: 12px 14px; border: 1px solid; }
  .fitScore .row1 { display: flex; align-items: baseline; gap: 8px; margin-bottom: 6px; }
  .fitScore .pct { font-size: 24px; font-weight: 750; letter-spacing: -0.02em; }
  .fitScore .word {
    margin-left: auto; font-size: 11px; font-weight: 700;
    letter-spacing: 0.05em; text-transform: uppercase;
  }
  .fitVerdict { font-size: 12.5px; line-height: 1.5; }
  .fitSection { margin-top: 12px; }
  .fitH {
    font-size: 10.5px; font-weight: 700; letter-spacing: 0.05em;
    text-transform: uppercase; color: #8a94a9; margin-bottom: 5px;
  }
  .fitLi { display: flex; gap: 7px; font-size: 12px; line-height: 1.45; margin: 4px 0; color: #3b455c; }
  .fitLi .ic { flex: none; font-weight: 700; }
  .langnote {
    display: none; padding: 8px 12px; font-size: 12px; line-height: 1.45;
    background: #fcf3e3; border-bottom: 1px solid #f1e2c3; color: #8a5300;
  }
  .langnote.on { display: block; }
  .scoring { text-align: center; padding: 22px 0 16px; }
  .scoring .label { font-weight: 600; font-size: 13.5px; }
  .spinner {
    width: 24px; height: 24px; margin: 0 auto 12px; border-radius: 50%;
    border: 3px solid #e3e9f4; border-top-color: #0b63e5;
    animation: sl-spin 0.7s linear infinite;
  }
  @keyframes sl-spin { to { transform: rotate(360deg); } }
`

export class Overlay {
  private host: HTMLDivElement
  private root: ShadowRoot
  private panel: HTMLDivElement
  private minimize: HTMLButtonElement
  private place: () => void
  private actions: HTMLDivElement
  private body: HTMLDivElement
  private cb: OverlayCallbacks
  private t: tOverlayContent
  private langNote!: HTMLDivElement
  private menu: HTMLDivElement | null = null
  private caretEl: HTMLButtonElement | null = null
  private unknownRefs = new Map<
    FormField,
    // input is null for page-pick cards (long/dynamic option lists).
    { item: HTMLElement; input: HTMLTextAreaElement | HTMLSelectElement | null; save: HTMLButtonElement }
  >()

  constructor(t: tOverlayContent, cb: OverlayCallbacks) {
    this.cb = cb
    this.t = t
    this.host = document.createElement('div')
    this.host.id = 'shortlisted-overlay-host'
    this.root = this.host.attachShadow({ mode: 'closed' })
    const style = document.createElement('style')
    style.textContent = CSS
    this.root.appendChild(style)

    this.panel = document.createElement('div')
    this.panel.className = 'panel'
    const head = document.createElement('div')
    head.className = 'head'
    const brand = document.createElement('div')
    brand.className = 'brand'
    const mark = brandMark('brandMark')
    const title = document.createElement('b')
    title.textContent = 'LazyHundred'
    brand.append(panelIcon('grip'), mark, title)
    brand.tabIndex = 0
    brand.title = t.movePanel
    brand.setAttribute('aria-label', 'LazyHundred · ' + t.movePanel)
    brand.setAttribute('role', 'group')
    this.minimize = document.createElement('button')
    this.minimize.type = 'button'
    this.minimize.onclick = () => this.collapse(!this.panel.classList.contains('collapsed'))
    this.collapse(false)
    const close = document.createElement('button')
    close.type = 'button'
    close.title = t.close
    close.setAttribute('aria-label', t.close)
    close.append(panelIcon('close'))
    close.onclick = () => {
      this.closeFillMenu()
      this.host.hidden = true
    }
    head.append(brand, this.minimize, close)
    this.place = positionPanel(this.panel, brand)

    this.actions = document.createElement('div')
    this.actions.className = 'actions'

    this.body = document.createElement('div')
    this.body.className = 'body'

    this.langNote = document.createElement('div')
    this.langNote.className = 'langnote'

    this.panel.append(head, this.langNote, this.actions, this.body)
    this.root.appendChild(this.panel)
    this.mount()
    this.keepAttached()
    this.renderIdle()
  }

  /**
   * Put ourselves back if the page takes us out of the DOM. Sites drop nodes
   * they don't own for all sorts of reasons — a failed React hydration
   * re-rendering its container, an SPA route change, a framework that owns
   * <html>, a script that tidies up "unexpected" elements. The panel simply
   * vanishing is indistinguishable from it never having appeared, so this
   * costs one observer and removes a whole class of report.
   *
   * Capped: if a page is determined to remove us, fighting it forever would
   * spin the main thread. Losing the panel is better than hanging the tab.
   */
  /**
   * <body>, not <html>. A div parented to <html> is invalid structure, and
   * pages do police it — frameworks that own the document, and scripts that
   * tidy "unexpected" nodes. body is where overlays are expected to live.
   */
  private mount() {
    const dialog = document.querySelector(APPLICATION_DIALOG)
    const parent = dialog?.getClientRects().length ? dialog : document.body ?? document.documentElement
    if (this.host.parentNode !== parent) {
      parent.appendChild(this.host)
      requestAnimationFrame(this.place)
    }
  }

  private keepAttached() {
    let reattached = 0
    const mo = new MutationObserver(() => {
      if (this.host.isConnected) {
        // Teamtailor can open or dismiss the application without navigating.
        if (this.host.parentNode !== document.body || document.getElementById('candidate_email')) this.mount()
        return
      }
      if (reattached >= 20) {
        console.warn('[shortlisted] panel removed by the page 20 times — giving up re-attaching')
        mo.disconnect()
        return
      }
      reattached++
      console.warn(`[shortlisted] panel removed by the page, re-attaching (${reattached})`)
      this.mount()
    })
    // Watch both: whichever parent we landed in, plus the document root, so a
    // wholesale replacement of body is seen too.
    mo.observe(document.documentElement, { childList: true, subtree: true, attributeFilter: ['aria-modal'] })
  }

  /**
   * Un-minimize. "Fill current tab" has to end with a panel the user can see —
   * filling silently behind a collapsed header looks like nothing happened.
   */
  show() {
    this.host.hidden = false
    this.collapse(false)
    this.place()
  }

  private collapse(collapsed: boolean) {
    this.panel.classList.toggle('collapsed', collapsed)
    const label = collapsed ? this.t.expand : this.t.minimize
    this.minimize.title = label
    this.minimize.setAttribute('aria-label', label)
    this.minimize.setAttribute('aria-expanded', String(!collapsed))
    this.minimize.replaceChildren(panelIcon(collapsed ? 'restore' : 'minimize'))
  }

  setPro(pro: boolean) {
    if (!pro && this.panel.classList.contains('pro')) {
      this.closeFillMenu()
      if (this.body.querySelector('#fitbox')) this.renderIdle()
    }
    this.panel.classList.toggle('pro', pro)
  }

  renderIdle() {
    this.actions.replaceChildren()
    this.menu = null
    this.body.replaceChildren()
    this.actions.append(this.fillRow(this.t.fillApplication), this.scoreButton())
    const footer = document.createElement('div')
    footer.className = 'privacy'
    for (const key of ['privacyPolicy', 'termsOfUse'] as const) {
      const link = document.createElement('a')
      link.href = legalLinks[key]
      link.target = '_blank'
      link.rel = 'noopener noreferrer'
      link.textContent = this.t[key]
      if (footer.childElementCount) footer.append('·')
      footer.append(link)
    }
    this.body.append(footer)
  }

  /** The split fill button: main action + chevron opening the CV menu. */
  private fillRow(label: string): HTMLElement {
    const row = document.createElement('div')
    row.className = 'fillRow'
    const btn = document.createElement('button')
    btn.className = 'fillBtn'
    btn.textContent = label
    btn.onclick = () => this.cb.onFill()
    const caret = document.createElement('button')
    caret.className = 'caretBtn'
    caret.setAttribute('aria-label', this.t.attachWhichCv)
    caret.append(menuCaret())
    caret.onclick = () => this.cb.onFillMenu()
    this.caretEl = caret
    row.append(btn, caret)
    return row
  }

  closeFillMenu() {
    this.menu?.remove()
    this.menu = null
    this.caretEl?.classList.remove('open')
  }

  /** CV choice dropdown: saved CVs to attach, or tailor a fresh one. */
  showFillMenu(resumes: { id: string; label: string; isDefault: boolean }[], templates: { id: string; name: string }[]) {
    if (this.menu) {
      this.closeFillMenu()
      return
    }
    const menu = document.createElement('div')
    menu.className = 'fillMenu'
    for (const r of resumes) {
      const b = document.createElement('button')
      b.className = 'mi'
      b.textContent = r.label
      if (r.isDefault) {
        const mark = document.createElement('span')
        mark.className = 'mark'
        mark.textContent = this.t.defaultMark
        b.append(mark)
      }
      b.onclick = () => {
        this.closeFillMenu()
        this.cb.onPickCv(r.id)
      }
      menu.append(b)
    }
    if (!resumes.length && !this.panel.classList.contains('pro')) {
      const hint = document.createElement('div')
      hint.className = 'note'
      hint.textContent = this.t.cvMissing
      menu.append(hint)
    }
    if (this.panel.classList.contains('pro')) {
      if (resumes.length > 0) {
        const sep = document.createElement('div')
        sep.className = 'sep'
        menu.append(sep)
      }
      const tailor = document.createElement('button')
      tailor.className = 'mi tailor'
      tailor.textContent = this.t.tailorNew
      tailor.onclick = () => {
        if (menu.querySelector('.tailorWrap')) return
        const wrap = document.createElement('div')
        wrap.className = 'tailorWrap'
        const note = document.createElement('input')
        note.type = 'text'
        note.placeholder = this.t.tailorNotePlaceholder
        const row = document.createElement('div')
        row.className = 'tailorRow'
        const sel = document.createElement('select')
        for (const tp of templates) {
          const o = document.createElement('option')
          o.value = tp.id
          o.textContent = tp.name
          sel.append(o)
        }
        const go = document.createElement('button')
        go.className = 'go'
        go.textContent = this.t.tailorGo
        go.onclick = () => {
          const noteText = note.value.trim()
          this.closeFillMenu()
          this.cb.onTailor(sel.value, noteText)
        }
        row.append(sel, go)
        wrap.append(note, row)
        menu.append(wrap)
        note.focus()
      }
      menu.append(tailor)
    }
    // Expand in flow directly under the fill row — attached, never floating.
    const fillRow = this.actions.querySelector('.fillRow')
    if (fillRow?.nextSibling) this.actions.insertBefore(menu, fillRow.nextSibling)
    else this.actions.append(menu)
    this.menu = menu
    this.caretEl?.classList.add('open')
  }

  private scoreButton(): HTMLButtonElement {
    const btn = document.createElement('button')
    btn.className = 'scoreBtn'
    btn.textContent = this.t.howDoIScore
    btn.onclick = () => this.cb.onScoreFit()
    return btn
  }

  /** Busy takeover: one spinner, one label — callers re-render when done. */
  showSpinner(label: string) {
    this.actions.replaceChildren()
    this.menu = null
    this.body.replaceChildren()
    const wrap = document.createElement('div')
    wrap.className = 'scoring'
    const spin = document.createElement('div')
    spin.className = 'spinner'
    const text = document.createElement('div')
    text.className = 'label'
    text.textContent = label
    wrap.append(spin, text)
    this.body.append(wrap)
  }

  renderFitLoading() {
    this.showSpinner(this.t.scoringFit)
  }

  renderFitResult(fit: QuickFitDisplay | null, error?: string) {
    // Rebuild the panel: the pinned action bar on top, the score (or the
    // error) scrolling beneath it.
    this.actions.replaceChildren()
    this.menu = null
    this.body.replaceChildren()
    this.actions.append(this.fillRow(this.t.fillApplication))

    const box = document.createElement('div')
    box.id = 'fitbox'
    if (!fit) {
      this.actions.append(this.scoreButton())
      box.className = 'note'
      box.textContent = error ?? this.t.scoringFailed
      this.body.append(box)
      return
    }
    // Percentage + band word in a light traffic-light box, verdict beneath.
    const band = fitBand(fit.score)
    const colors = FIT_COLORS[band]
    const words: Record<FitBand, string> = {
      longShot: this.t.fitLongShot,
      borderline: this.t.fitBorderline,
      worthAShot: this.t.fitWorthAShot,
      goodFit: this.t.fitGoodFit,
      strongFit: this.t.fitStrongFit,
    }
    const score = document.createElement('div')
    score.className = 'fitScore'
    score.style.background = colors.bg
    score.style.borderColor = colors.border
    const row1 = document.createElement('div')
    row1.className = 'row1'
    const pct = document.createElement('span')
    pct.className = 'pct'
    pct.style.color = colors.fg
    pct.textContent = fitPercent(fit.score)
    const word = document.createElement('span')
    word.className = 'word'
    word.style.color = colors.fg
    word.textContent = words[band]
    row1.append(pct, word)
    const verdict = document.createElement('div')
    verdict.className = 'fitVerdict'
    verdict.textContent = fit.verdict
    score.append(row1, verdict)
    box.append(score)

    box.append(
      this.fitList(this.t.leadWithHeader, fit.strengths, '✓', '#137a52'),
      this.fitList(this.t.gapsHeader, fit.gaps, '–', '#8a5300'),
    )
    // The report often names things the user HAS but never told us — give
    // them the one-click road to say so.
    const hint = document.createElement('div')
    hint.className = 'note'
    hint.textContent = this.t.updateProfileHint
    const upd = document.createElement('button')
    upd.className = 'scoreBtn'
    upd.textContent = this.t.updateProfile
    upd.onclick = () => this.cb.onUpdateProfile()
    box.append(hint, upd)
    this.body.append(box)
  }

  private fitList(header: string, items: string[], icon: string, color: string): HTMLElement {
    const section = document.createElement('div')
    if (!items.length) return section
    section.className = 'fitSection'
    const h = document.createElement('div')
    h.className = 'fitH'
    h.textContent = header
    section.append(h)
    for (const item of items) {
      const li = document.createElement('div')
      li.className = 'fitLi'
      const ic = document.createElement('span')
      ic.className = 'ic'
      ic.textContent = icon
      ic.style.color = color
      const txt = document.createElement('span')
      txt.textContent = item
      li.append(ic, txt)
      section.append(li)
    }
    return section
  }

  private fitBox(): HTMLElement | null {
    return this.root.getElementById?.('fitbox') ?? this.body.querySelector('#fitbox')
  }

  renderResult(
    result: FillResult,
    resumes: { id: string; label: string; isDefault: boolean }[],
    attachedResumeLabel: string | null,
  ) {
    this.actions.replaceChildren()
    this.menu = null
    this.body.replaceChildren()
    this.unknownRefs.clear()

    this.actions.append(this.fillRow(this.t.fillAgain), this.scoreButton())

    const stat = document.createElement('div')
    stat.className = 'stat'
    stat.textContent = this.t.filledFields(result.filled.length)
    this.body.append(stat)

    // The form wants a CV but none is saved: ask for it right here, like any
    // other unanswered question. Upload saves it to the bank AND attaches it.
    if (result.resumeFields.length > 0 && resumes.length === 0) {
      const wrap = document.createElement('div')
      wrap.className = 'item review'
      const q = document.createElement('div')
      q.className = 'q'
      q.textContent = this.t.cvMissing
      const pick = document.createElement('button')
      pick.className = 'save'
      pick.textContent = this.t.uploadCv
      const input = document.createElement('input')
      input.type = 'file'
      input.accept = 'application/pdf'
      input.style.display = 'none'
      pick.onclick = () => input.click()
      input.onchange = () => {
        const file = input.files?.[0]
        if (!file) return
        pick.disabled = true
        this.cb.onUploadResume(file)
      }
      wrap.append(q, pick, input)
      this.body.append(wrap)
    }

    if (result.resumeFields.length > 0 && resumes.length > 0) {
      const wrap = document.createElement('div')
      wrap.className = 'item'
      const q = document.createElement('div')
      q.className = 'q'
      q.textContent = attachedResumeLabel ? this.t.cvAttached(attachedResumeLabel) : this.t.attachWhichCv
      const row = document.createElement('div')
      row.className = 'resumeRow'
      const sel = document.createElement('select')
      for (const r of resumes) {
        const opt = document.createElement('option')
        opt.value = r.id
        opt.textContent = r.label
        if (r.isDefault) opt.selected = true
        sel.appendChild(opt)
      }
      const attach = document.createElement('button')
      attach.className = 'save'
      attach.textContent = attachedResumeLabel ? this.t.swap : this.t.attach
      attach.onclick = () => this.cb.onPickResume(sel.value)
      row.append(sel, attach)
      wrap.append(q, row)
      // See exactly what's going with this application — opens the attached
      // PDF in a new tab.
      if (attachedResumeLabel) {
        const pv = document.createElement('button')
        pv.className = 'pvLink'
        pv.textContent = this.t.previewCv
        pv.onclick = () => this.cb.onPreviewCv()
        wrap.append(pv)
      }
      this.body.append(wrap)
    }

    if (result.unknown.length) {
      const h = document.createElement('div')
      h.className = 'stat'
      h.textContent = this.t.newQuestionsHeader
      this.body.append(h)
      for (const field of result.unknown) {
        this.body.append(this.unknownItem(field))
      }
    }

    if (result.skipped.length) {
      const note = document.createElement('div')
      note.className = 'note'
      note.textContent = this.t.skippedDemographic(result.skipped.length)
      this.body.append(note)
    }

    if (!result.unknown.length) {
      const note = document.createElement('div')
      note.className = 'note'
      note.textContent = this.t.allDone
      this.body.append(note)
    }
  }

  // Above this many options we stop replicating the dropdown: the page's own
  // widget is the source of truth (dynamic lists load there, search works
  // there), and a half-copied list would mislead.
  private static MAX_PANEL_OPTIONS = 25

  private unknownItem(field: FormField): HTMLElement {
    const item = document.createElement('div')
    item.className = 'item unknown'
    const q = document.createElement('div')
    q.className = 'q'
    q.textContent = field.label
    q.style.cursor = 'pointer'
    const jumpToField = () => {
      field.el.scrollIntoView({ behavior: 'smooth', block: 'center' })
      flashField(field.el)
    }
    q.onclick = jumpToField

    const isChoice = field.kind === 'select' || field.kind === 'radio' || field.kind === 'combobox'
    const opts = isChoice ? (optionsOf(field) ?? []) : undefined

    // Long or dynamically-loaded lists: hand the pick to the page itself —
    // the user's choice comes back through the form watcher.
    if (opts && (opts.length === 0 || opts.length > Overlay.MAX_PANEL_OPTIONS)) {
      const hint = document.createElement('div')
      hint.className = 'src'
      hint.textContent = this.t.pickOnPageHint
      const go = document.createElement('button')
      go.className = 'save'
      go.textContent = this.t.pickOnPage
      go.onclick = () => {
        jumpToField()
        window.setTimeout(() => {
          field.el.focus()
          try {
            ;(field.el as HTMLSelectElement & { showPicker?: () => void }).showPicker?.()
          } catch {
            // Needs user activation on some pages — focus alone still helps.
          }
        }, 350)
      }
      item.append(q, hint, go)
      this.unknownRefs.set(field, { item, input: null, save: go })
      return item
    }

    // Fields with fixed choices get the page's real options — free text could
    // never be applied to them. Everything else gets a textarea.
    let input: HTMLTextAreaElement | HTMLSelectElement
    if (opts && opts.length > 0) {
      const sel = document.createElement('select')
      const rebuild = (list: string[]) => {
        const selected = sel.value
        const ph = document.createElement('option')
        ph.value = ''
        ph.textContent = this.t.pickOne
        ph.disabled = true
        ph.selected = true
        sel.replaceChildren(ph)
        for (const o of list) {
          const opt = document.createElement('option')
          opt.value = o
          opt.textContent = o
          sel.append(opt)
        }
        if (selected && list.includes(selected)) sel.value = selected
      }
      rebuild(opts)
      // Pages populate dropdowns late — re-read the live options on focus so
      // the panel never offers yesterday's list.
      sel.onfocus = () => {
        const fresh = optionsOf(field) ?? []
        if (fresh.length && (fresh.length !== sel.options.length - 1 || fresh.some((o, i) => sel.options[i + 1]?.value !== o))) {
          rebuild(fresh)
        }
      }
      input = sel
    } else {
      const ta = document.createElement('textarea')
      ta.placeholder = this.t.answerPlaceholder
      input = ta
    }
    const save = document.createElement('button')
    save.className = 'save'
    save.textContent = this.t.saveAndFill
    save.onclick = () => {
      const answer = input.value.trim()
      if (!answer) return
      this.cb.onAnswer(field, answer)
      item.style.opacity = '0.55'
      save.textContent = this.t.saved
      save.disabled = true
    }
    item.append(q, input, save)
    this.unknownRefs.set(field, { item, input, save })
    return item
  }

  /** Show a captured value on a card that has no input (page-pick cards). */
  private showPickedValue(r: { item: HTMLElement; save: HTMLButtonElement }, value: string) {
    let v = r.item.querySelector<HTMLElement>('.pickedVal')
    if (!v) {
      v = document.createElement('div')
      v.className = 'q pickedVal'
      r.item.insertBefore(v, r.save)
    }
    v.textContent = value
  }

  /** The user answered this question directly in the form — reflect it. */
  markAnsweredFromForm(field: FormField, value: string) {
    const r = this.unknownRefs.get(field)
    if (!r) return
    if (r.input) r.input.value = value
    else this.showPickedValue(r, value)
    r.item.style.opacity = '0.55'
    r.save.textContent = this.t.saved
    r.save.disabled = true
  }

  /** AI answered this field: show the value for review; Save banks it. */
  markAiFilled(field: FormField, value: string) {
    const r = this.unknownRefs.get(field)
    if (!r) return
    if (r.input) r.input.value = value
    else this.showPickedValue(r, value)
    r.item.style.borderColor = '#0b63e5'
    if (!r.item.querySelector('.ai-src')) {
      const note = document.createElement('div')
      note.className = 'src ai-src'
      note.textContent = this.t.aiFilled
      r.item.insertBefore(note, r.input ?? r.save)
    }
  }

  /** Transient status line for the assist pass; empty message hides it. */
  aiNote(message: string) {
    let n = this.body.querySelector('#ainote') as HTMLElement | null
    if (!message) {
      n?.remove()
      return
    }
    if (!n) {
      n = document.createElement('div')
      n.id = 'ainote'
      n.className = 'note'
      this.body.append(n)
    }
    n.textContent = message
  }

  /** Amber strip under the header: "this job is in a language you don't list". */
  showLanguageNotice(message: string) {
    this.langNote.textContent = message
    this.langNote.classList.add('on')
  }

  setBusy() {
    this.actions.replaceChildren()
    this.menu = null
    this.body.replaceChildren()
    const note = document.createElement('div')
    note.className = 'note'
    note.textContent = this.t.filling
    this.body.append(note)
  }
}
