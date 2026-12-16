// The batch apply bar: a small strip at the bottom of each job's page while a
// batch runs. "3 of 20 · Acme · Sales Rep · Filled 14 · 2 need you", with
// Skip / Later / I sent it. Never a submit button of ours: the person presses
// the site's own.
//
// Like the on-page panel (overlay.ts), it renders into a CLOSED shadow root
// with its own injected <style>, so nothing of ours reaches the page and the
// page's CSS can't reach in. No Tailwind here, ever.

import { brandMark } from './icons'
import type { tApplyBarContent } from './i18n-bridge'

export interface ApplyBarHandlers {
  onSkip: () => void
  onLater: () => void
  onSentIt: () => void
  onStay: () => void
  onResume: () => void
  /** "Did it go through?" Yes / No. */
  onSentYes: () => void
  onSentNo: () => void
  /** A "needs you" chip was clicked: show that field. */
  onGap: (index: number) => void
}

type Mode =
  | { kind: 'filling' }
  /** ai: how many of the filled answers our AI wrote (outlined blue on the page). */
  | { kind: 'ready'; filled: number; ai: number; gaps: string[]; cv: string | null }
  | { kind: 'needsYou'; message: string }
  | { kind: 'waiting' }
  | { kind: 'sent'; seconds: number }
  | { kind: 'paused' }
  /** Submit was pressed and the page didn't say how it went: ask. */
  | { kind: 'ask' }

const HOST_ID = 'lazyhundred-apply-bar'

// Same palette as the side panel and the dashboard and the on-page panel.
const CSS = `
  :host { all: initial; }
  * { box-sizing: border-box; font-family: -apple-system, system-ui, sans-serif; }
  .bar {
    position: fixed; left: 50%; bottom: 16px; transform: translateX(-50%); z-index: 2147483646;
    width: min(620px, calc(100vw - 24px)); display: flex; flex-direction: column; gap: 6px;
    background: #ffffff; color: #0a1633; border: 1px solid #e3e9f4; border-radius: 14px;
    box-shadow: 0 12px 32px rgba(10,22,51,.14), 0 2px 6px rgba(10,22,51,.06);
    padding: 9px 10px 9px 12px; font-size: 13px; line-height: 1.4;
  }
  .row { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .mark { display: block; width: 20px; height: 20px; flex: none; }
  .title { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .title b { font-weight: 650; }
  .dim { color: #5d6982; }
  .btns { display: flex; gap: 6px; flex: none; }
  button { font-family: inherit; cursor: pointer; border-radius: 8px; font-size: 12.5px; font-weight: 600;
    padding: 6px 10px; border: 1px solid #e3e9f4; background: #ffffff; color: #0a1633; }
  button:hover { background: #f5f7fb; }
  button.main { background: #0b63e5; border-color: #0b63e5; color: #fff; }
  button.main:hover { background: #0850bd; }
  .status { color: #5d6982; font-size: 12px; }
  .status .warn { color: #8a5300; font-weight: 600; }
  .status .good { color: #137a52; font-weight: 650; }
  .status .ai { color: #0b63e5; font-weight: 600; }
  .hint { font-size: 12px; color: #8a5300; background: #fcf3e3; border: 1px solid #f1e2c3;
    border-radius: 8px; padding: 5px 8px; }
  .chips { display: flex; flex-wrap: wrap; gap: 5px; }
  .chip { font-size: 11.5px; font-weight: 600; padding: 3px 8px; border-radius: 6px; max-width: 220px;
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
    background: #fcf3e3; color: #8a5300; border: 1px solid #f1e2c3; }
  .chip:hover { background: #f8e9cd; }
`

export class ApplyBar {
  private host: HTMLElement
  private root: ShadowRoot
  private bar: HTMLDivElement
  private header = ''
  private mode: Mode = { kind: 'filling' }
  private hint: string | null = null

  constructor(
    private t: tApplyBarContent,
    private h: ApplyBarHandlers,
  ) {
    document.getElementById(HOST_ID)?.remove()
    this.host = document.createElement('div')
    this.host.id = HOST_ID
    this.root = this.host.attachShadow({ mode: 'closed' })
    const style = document.createElement('style')
    style.textContent = CSS
    this.bar = document.createElement('div')
    this.bar.className = 'bar'
    this.root.append(style, this.bar)
    ;(document.body ?? document.documentElement).appendChild(this.host)
    this.render()
  }

  /** "3 of 20 · Acme · Sales Rep" */
  setHeader(position: number, total: number, company: string | null, title: string | null): void {
    this.header = [this.t.position(position, total), company, title].filter(Boolean).join(' · ')
    this.render()
  }

  set(mode: Mode): void {
    this.mode = mode
    this.render()
  }

  /** A line of advice under the bar (CAPTCHA, not accepted, several pages); null clears it. */
  setHint(text: string | null): void {
    this.hint = text
    this.render()
  }

  remove(): void {
    this.host.remove()
  }

  private button(label: string, onClick: () => void, main = false): HTMLButtonElement {
    const b = document.createElement('button')
    b.type = 'button'
    b.textContent = label
    if (main) b.className = 'main'
    b.addEventListener('click', (e) => {
      e.preventDefault()
      e.stopPropagation()
      onClick()
    })
    return b
  }

  private span(text: string, cls?: string): HTMLSpanElement {
    const s = document.createElement('span')
    s.textContent = text
    if (cls) s.className = cls
    return s
  }

  private render(): void {
    const t = this.t
    const m = this.mode
    this.bar.replaceChildren()

    const top = document.createElement('div')
    top.className = 'row'
    const mark = brandMark('mark')
    const title = document.createElement('div')
    title.className = 'title'
    const btns = document.createElement('div')
    btns.className = 'btns'

    if (m.kind === 'sent') {
      title.append(this.span(t.sent, 'good'), this.span(` · ${t.nextIn(m.seconds)}`, 'dim'))
      btns.append(this.button(t.stay, this.h.onStay))
    } else if (m.kind === 'ask') {
      title.append(this.span(`${this.header} · `), this.span(t.didItSend, 'warn'))
      btns.append(this.button(t.yesSent, this.h.onSentYes, true), this.button(t.notSent, this.h.onSentNo))
    } else if (m.kind === 'paused') {
      title.append(this.span(`${this.header} · `), this.span(t.paused, 'dim'))
      btns.append(this.button(t.resume, this.h.onResume, true))
    } else {
      title.append(this.span(this.header))
      btns.append(
        this.button(t.skip, this.h.onSkip),
        this.button(t.later, this.h.onLater),
        this.button(t.iSentIt, this.h.onSentIt),
      )
    }
    top.append(mark, title, btns)
    this.bar.append(top)

    const status = document.createElement('div')
    status.className = 'status'
    if (m.kind === 'filling') status.textContent = t.filling
    else if (m.kind === 'waiting') status.textContent = t.waiting
    else if (m.kind === 'needsYou') status.append(this.span(m.message, 'warn'))
    else if (m.kind === 'ready') {
      const parts: HTMLElement[] = [this.span(t.filled(m.filled))]
      if (m.ai) parts.push(this.span(' · '), this.span(t.aiFilled(m.ai), 'ai'))
      if (m.gaps.length) parts.push(this.span(' · '), this.span(t.needYou(m.gaps.length), 'warn'))
      if (m.cv) parts.push(this.span(` · ${t.cvAttached(m.cv)}`))
      parts.push(this.span(` · ${m.gaps.length ? t.fillTheseHint : t.checkThenSubmit}`))
      status.append(...parts)
    }
    if (status.childNodes.length) this.bar.append(status)

    if (m.kind === 'ready' && m.gaps.length) {
      const chips = document.createElement('div')
      chips.className = 'chips'
      m.gaps.slice(0, 12).forEach((label, i) => {
        const c = this.button(label, () => this.h.onGap(i))
        c.className = 'chip'
        c.title = label
        chips.append(c)
      })
      this.bar.append(chips)
    }

    if (this.hint && m.kind !== 'sent') {
      const hint = document.createElement('div')
      hint.className = 'hint'
      hint.textContent = this.hint
      this.bar.append(hint)
    }
  }
}
