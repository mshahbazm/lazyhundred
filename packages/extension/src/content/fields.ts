// Field discovery + native value setting. Framework-agnostic: works on plain
// forms and React/Vue-controlled inputs (Greenhouse, Ashby, Workable are SPAs).

import type { FormQuestionType } from '@lazyhundred/shared'
import { comboboxContainer, comboboxLabel, comboboxOptionsSync, isCombobox } from './combobox'
import { COVER_LETTER_FILE_RE, RESUME_FILE_RE } from './profileMap'

export type Fillable = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement

export interface FormField {
  el: Fillable
  kind:
    | 'text' | 'email' | 'tel' | 'url' | 'number' | 'textarea' | 'select'
    | 'file' | 'checkbox' | 'radio' | 'date'
    // A dropdown built out of divs — react-select, MUI, Vuetify and the rest.
    // Behaves like 'select' to the user and to us; see content/combobox.ts.
    | 'combobox'
  label: string
  required: boolean
  radioGroup?: HTMLInputElement[] // all radios sharing this name
}

const KIND_TYPE: Record<FormField['kind'], FormQuestionType> = {
  text: 'text',
  email: 'email',
  tel: 'phone',
  url: 'url',
  number: 'number',
  textarea: 'textarea',
  select: 'select',
  combobox: 'select',
  radio: 'select',
  file: 'file',
  checkbox: 'boolean',
  date: 'date',
}

/** A field's kind as the API names question types (one checkbox is a yes/no; radios and custom dropdowns are a select). */
export const questionTypeOf = (f: FormField): FormQuestionType => KIND_TYPE[f.kind]

const SKIP_TYPES = new Set(['hidden', 'submit', 'button', 'reset', 'image', 'password', 'search'])

// Secrets we refuse to touch. Chrome gives an extension with host access the
// same reach over a password box as over any other input — nothing in the
// browser stops us reading one. So the line has to be drawn here, and drawn at
// COLLECTION: a field that never enters the field list can't be filled, can't
// be written to the answer bank, can't be mirrored to the account, and can't
// be sent to the model, no matter what any later code does.
//
// This deliberately costs us a little filling. Some applications really do ask
// for a national ID or bank details for payroll; the user types those in
// themselves. Holding someone's passport number is not worth saving them a
// keystroke.
const SENSITIVE_AUTOCOMPLETE = /^(cc-|new-password|current-password|one-time-code)/
// Anchored at BOTH ends. Label text arrives as concatenated DOM nodes, so a
// short token matching mid-word is not hypothetical: Lever's resume input
// reads "Resume/CV" + "Couldn't auto-read resume", which runs together as
// "CVCouldn't" and matched a trailing-unanchored /cvc/. That silently dropped
// the CV field and the attach step did nothing.
// Every entry must be a term that is ONLY ever a secret. Bare "pin" and "nino"
// were dropped for being ordinary words first ("pin your top achievement", and
// a given name) — a real PIN field is type=password anyway, and NI numbers are
// already covered by the spelled-out phrase.
const SENSITIVE_LABEL =
  /\b(?:password|passcode|cvv|cvc|iban|ssn|pin\s*(?:code|number)|card\s*number|credit\s*card|debit\s*card|security\s*code|sort\s*code|routing\s*number|account\s*number|social\s*security|passport\s*number|national\s*insurance|tax\s*id|verification\s*code|one[\s-]?time\s*code)\b/i

/**
 * True for anything that looks like a credential, a payment detail or a
 * government identifier. Checked against the field's own attributes AND its
 * visible label, because plenty of forms carry no useful attributes at all.
 */
export function isSensitiveField(el: Fillable, label = labelFor(el)): boolean {
  const autocomplete = (el.getAttribute('autocomplete') ?? '').toLowerCase()
  if (SENSITIVE_AUTOCOMPLETE.test(autocomplete)) return true
  if ((el as HTMLInputElement).type === 'password') return true
  // A file input is never a password, card or ID field — those are typed, not
  // uploaded. Exempting it keeps the CV attach, the single most valuable thing
  // we do, out of reach of a label-text false positive entirely.
  if ((el as HTMLInputElement).type === 'file') return false
  return SENSITIVE_LABEL.test(`${el.name} ${el.id} ${label}`)
}

export function labelFor(el: Fillable): string {
  const texts: string[] = []
  const push = (t: string | null | undefined) => {
    const clean = (t ?? '').replace(/\s+/g, ' ').trim()
    if (clean) texts.push(clean)
  }

  const tree = el.getRootNode()
  const scope = tree instanceof ShadowRoot ? tree : el.ownerDocument
  if (tree instanceof ShadowRoot && tree.host.matches('spl-dropzone')) {
    const heading = tree.host.closest('spl-form-field')?.previousElementSibling
    if (heading?.matches('spl-typography-title')) push(heading.textContent)
  }
  if (el.id) {
    const lab = scope.querySelector(`label[for="${CSS.escape(el.id)}"]`)
    push(lab?.textContent)
  }
  const aria = el.getAttribute('aria-label')
  push(aria)
  const labelledBy = el.getAttribute('aria-labelledby')
  if (labelledBy) {
    for (const id of labelledBy.split(/\s+/)) {
      push(scope.getElementById(id)?.textContent)
    }
  }
  if (texts.length === 0) {
    // Zoho puts the visible label outside several layers of custom elements.
    if (el.name.startsWith('rec-form_')) push(el.closest('.crc-form-row')?.querySelector('.crm-from-label')?.textContent)
    const wrapping = el.closest('label')
    push(wrapping?.querySelector(':scope > .application-label')?.textContent)
    if (wrapping && !texts.length) {
      const clone = wrapping.cloneNode(true) as HTMLElement
      clone.querySelectorAll('input,textarea,select').forEach((n) => n.remove())
      push(clone.textContent)
    }
  }
  if (texts.length === 0) {
    // Walk up a few levels looking for a label/legend/heading sibling above the input.
    let node: HTMLElement | null = el.parentElement
    for (let depth = 0; node && depth < 4 && texts.length === 0; depth++, node = node.parentElement) {
      const cand = node.querySelector(':scope > label, :scope > legend, :scope > .label, :scope > span, :scope > div > label')
      if (cand && !cand.contains(el)) push(cand.textContent)
    }
  }
  if (texts.length === 0) {
    // Nearest preceding text block: at each ancestor level, scan the previous
    // siblings of the branch we came up through for an element with real text
    // and no form controls. This is how most ATS custom questions are built —
    // e.g. Lever's <div class="application-label">Question?</div> right above
    // the input's wrapper.
    let child: HTMLElement | null = el
    for (let depth = 0; child && depth < 4 && texts.length === 0; depth++) {
      let sib = child.previousElementSibling as HTMLElement | null
      while (sib && texts.length === 0) {
        if (!sib.querySelector('input,textarea,select')) {
          const t = sib.textContent?.replace(/\s+/g, ' ').trim() ?? ''
          if (t.length > 2 && t.length < 400) push(t)
        }
        sib = sib.previousElementSibling as HTMLElement | null
      }
      child = child.parentElement
    }
  }
  if (texts.length === 0) push((el as HTMLInputElement).placeholder)
  if (texts.length === 0) push(el.getAttribute('name')?.replace(/[_\-\[\]]/g, ' '))

  const label = (texts[0] ?? '').slice(0, 300)
  if (/^(first|last)$/i.test(label) && el.name === label.toLowerCase() + '_name') return label + ' name'
  if (/^address\s*\*?$/i.test(label)) {
    const part = (el as HTMLInputElement).placeholder || el.name
    if (/^(city|postal(?: code)?|state(?:\/province)?|zip code)$/i.test(part)) return part
  }
  return label
}

const PLACEHOLDER_OPTION = /^(select|choose|please select|pick one|--)/i

/**
 * Everything that hints at what a file input is FOR. The visible label is not
 * enough on its own: Greenhouse labels both its CV and cover-letter inputs
 * "Attach", because the label is the button you click. Read that alone and
 * neither field is recognised, so the CV silently never attaches.
 *
 * Attributes come first and separately from surrounding text. On a form where
 * the CV and cover-letter blocks sit side by side, one shared ancestor
 * mentions both, so nearby text is only consulted when the element itself says
 * nothing — otherwise a cover-letter slot can look like a CV slot and get the
 * CV attached to it.
 */
export function fileFieldRole(el: HTMLInputElement, label: string): 'resume' | 'cover-letter' | 'unknown' {
  const own = [el.id, el.name, el.getAttribute('aria-label') ?? '', el.getAttribute('accept') ?? '', label]
    .join(' ')
    .replace(/[_-]+/g, ' ')
  if (COVER_LETTER_FILE_RE.test(own)) return 'cover-letter'
  if (RESUME_FILE_RE.test(own)) return 'resume'

  let near = ''
  let node: HTMLElement | null = el.parentElement
  for (let i = 0; node && i < 3; i++, node = node.parentElement) near = node.textContent ?? ''
  near = near.replace(/[_-]+/g, ' ')
  const cover = COVER_LETTER_FILE_RE.test(near)
  const resume = RESUME_FILE_RE.test(near)
  // Both mentioned nearby means we are reading a shared wrapper, not this
  // field's own description — better to say nothing than to guess wrong.
  if (cover && resume) return 'unknown'
  if (cover) return 'cover-letter'
  if (resume) return 'resume'
  return 'unknown'
}

/** The real answer choices of a select/radio field; undefined for free-text fields. */
export function optionsOf(f: FormField): string[] | undefined {
  // A custom dropdown can only list its options by opening the popup and
  // waiting a frame for the component to render it, which this synchronous
  // call cannot do. Answer only when a backing <select> makes it free;
  // otherwise the panel falls through to "pick it on the page", and the form
  // watcher records whatever the user chooses.
  if (f.kind === 'combobox') return comboboxOptionsSync(f.el)
  if (f.el instanceof HTMLSelectElement) {
    return Array.from(f.el.options)
      .filter((o) => o.value !== '' && !PLACEHOLDER_OPTION.test(o.textContent?.trim() ?? ''))
      .map((o) => o.textContent?.trim() ?? '')
      .filter(Boolean)
      .slice(0, 80)
  }
  if (f.radioGroup) {
    return f.radioGroup.map((r) => labelFor(r) || r.value).filter(Boolean).slice(0, 80)
  }
  return undefined
}

// SmartRecruiters puts the actual controls inside open web components.
// Scope traversal to that board and never descend into our own overlay.
export function applicationControls(root: ParentNode, selector = 'input, textarea, select'): Fillable[] {
  const controls = Array.from(root.querySelectorAll<Fillable>(selector))
  const doc = root.ownerDocument ?? (root as Document)
  if (doc.location?.hostname === 'jobs.smartrecruiters.com') {
    for (const host of root.querySelectorAll('*')) {
      if (host.shadowRoot && /^(spl|oc)-/.test(host.localName)) {
        controls.push(...applicationControls(host.shadowRoot, selector))
      }
    }
  }
  return controls
}

export function collectFields(root: ParentNode): FormField[] {
  const els = applicationControls(root)
  const fields: FormField[] = []
  const doc = root.ownerDocument ?? (root as Document)
  const hostname = doc.location?.hostname
  const excludedFiles = new Set<HTMLInputElement>()
  // Jobvite mounts both file pickers under body. Bind only the one whose
  // own paste option identifies a résumé, never the cover-letter picker.
  if (hostname === 'jobs.jobvite.com' && root.querySelector('.jv-apply-with')) {
    for (const picker of doc.querySelectorAll('.jv-add-attachment')) {
      const paste = picker.querySelector<HTMLTextAreaElement>('textarea[id^="jv-paste-resume-textarea"]')
      const file = picker.querySelector<HTMLInputElement>('input[type="file"]')
      if (!file) continue
      const description = paste ? labelFor(paste) + ' ' + paste.placeholder : ''
      if (RESUME_FILE_RE.test(description) && !COVER_LETTER_FILE_RE.test(description)) {
        if (!els.includes(file)) els.push(file)
      } else excludedFiles.add(file)
    }
  }
  // Workable keeps the parts of a composite address mounted offscreen.
  // Editing them would append a second location to the displayed address.
  const compositeAddress = hostname === 'apply.workable.com' && root.querySelector('input#address[name="address"]')

  const seenRadios = new Set<HTMLInputElement>()
  // One custom dropdown renders several controls — react-select pairs a
  // visible combobox input with a hidden <select>, and Select2 keeps the
  // original <select> alongside its own. Collecting each of them turns one
  // question into two or three identical rows in the panel, which is what the
  // duplicated "Pronouns" entries were.
  const claimed = new Set<Element>()

  for (const el of els) {
    if (!(el instanceof HTMLElement) || el.disabled || claimed.has(el)) continue
    if (el instanceof HTMLInputElement && (SKIP_TYPES.has(el.type) || excludedFiles.has(el))) continue
    if (compositeAddress && el.id === el.name && /^(city|postcode|country)$/.test(el.name)) continue
    // Lever labels its voluntary disability signature simply "Name".
    // Exclude the whole EEO group before matching, banking or preparing answers.
    if (/^eeo\[/i.test(el.name) || /captcha/i.test(el.name + ' ' + el.id)) continue
    if (el.closest('.crc-captcha, rec-captcha-component, [inert], #resumator-xml-value')) continue
    if (el.type === 'file') {
      // Import widgets can replace every answer. Only attach to the final CV field.
      const tree = el.getRootNode()
      if (el.closest('portal-easy-resume-component, [class*="ashby-application-form-auto"], [class*="_autofillPane_"]') ||
          (tree instanceof ShadowRoot && tree.host.closest('oc-apply-with-resume'))) continue
    } else if (!el.getClientRects().length && !['radio', 'checkbox', 'select-one', 'select-multiple'].includes(el.type)) {
      // A hidden parent leaves the control's own computed display unchanged.
      continue
    }
    const label = labelFor(el)
    if (isSensitiveField(el, label) || /please leave this field blank/i.test(label)) continue

    if (isCombobox(el)) {
      const box = comboboxContainer(el)
      if (claimed.has(box)) continue
      claimed.add(box)
      // Everything else inside this widget belongs to it, not to the form.
      for (const inner of box.querySelectorAll('input, textarea, select')) claimed.add(inner)
      fields.push({
        el,
        kind: 'combobox',
        label: comboboxLabel(el) || label,
        required: el.getAttribute('aria-required') === 'true' || el.required || /\*\s*$/.test(label),
      })
      continue
    }

    // Readonly is normally a display-only field, but it comes AFTER the
    // combobox check: Vuetify and Element Plus make their dropdown input
    // readonly on purpose.
    if ((el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) && el.readOnly) continue
    const style = el.ownerDocument.defaultView?.getComputedStyle(el)
    const hidden = style && (style.display === 'none' || style.visibility === 'hidden')
    // Keep hidden file inputs (ATSes hide them behind styled buttons); skip other hidden inputs.
    if (hidden && !(el instanceof HTMLInputElement && el.type === 'file')) continue

    const required =
      el.required || el.getAttribute('aria-required') === 'true' || /\*\s*$/.test(label)

    if (el instanceof HTMLInputElement && el.type === 'radio') {
      const name = el.name
      if (!name || seenRadios.has(el)) continue
      const tree = el.getRootNode()
      const scope = tree instanceof ShadowRoot ? tree : root
      const group = Array.from(
        scope.querySelectorAll<HTMLInputElement>(`input[type=radio][name="${CSS.escape(name)}"]`),
      )
      for (const radio of group) seenRadios.add(radio)
      // Label of a radio group = the question, not the option: look above the group.
      const groupLabel = groupQuestionLabel(el) || label
      fields.push({ el, kind: 'radio', label: groupLabel, required, radioGroup: group })
      continue
    }

    const kind: FormField['kind'] =
      el instanceof HTMLTextAreaElement
        ? 'textarea'
        : el instanceof HTMLSelectElement
          ? 'select'
          : el.type === 'file'
            ? 'file'
            : el.type === 'checkbox'
              ? 'checkbox'
              : el.type === 'email'
                ? 'email'
                : el.type === 'tel'
                  ? 'tel'
                  : el.type === 'url'
                    ? 'url'
                    : el.type === 'number'
                      ? 'number'
                      : el.type === 'date'
                        ? 'date'
                        : 'text'

    fields.push({ el, kind, label, required })
  }
  return fields
}

function groupQuestionLabel(radio: HTMLInputElement): string {
  let node: HTMLElement | null = radio.parentElement
  for (let depth = 0; node && depth < 6; depth++, node = node.parentElement) {
    const legend = node.querySelector(':scope > legend, :scope > .label, :scope > label:first-child, :scope > div:first-child > label')
    if (legend && !legend.querySelector('input')) {
      const t = legend.textContent?.replace(/\s+/g, ' ').trim()
      if (t && t.length > 3) return t.slice(0, 300)
    }
  }
  return ''
}

/**
 * Pulse a brand-colored outline on a field so the user can see exactly which
 * element the panel is talking about. Inline styles with !important so host
 * page CSS can't suppress it; restores the element's style afterwards.
 */
export function flashField(el: HTMLElement): void {
  const isTiny = el instanceof HTMLInputElement && (el.type === 'radio' || el.type === 'checkbox')
  const target = isTiny ? ((el.closest('fieldset, li, div') as HTMLElement) ?? el) : el
  const prev = target.getAttribute('style')
  target.style.setProperty('outline', '3px solid #0b63e5', 'important')
  target.style.setProperty('outline-offset', '3px', 'important')
  target.style.setProperty('border-radius', '6px', 'important')
  target.style.setProperty('transition', 'outline-color 0.5s ease', 'important')
  window.setTimeout(() => target.style.setProperty('outline-color', 'transparent', 'important'), 1600)
  window.setTimeout(() => {
    if (prev) target.setAttribute('style', prev)
    else target.removeAttribute('style')
  }, 2200)
}

// React instruments the value property per-node and swallows updates whose
// value matches its tracker — resetting the tracker forces it to see ours.
type Tracked = { _valueTracker?: { setValue(v: string): void } }

// Set a value the way a user would: real focus, a keystroke lifecycle with a
// proper InputEvent, real blur. Validation layers variously watch keyup,
// beforeinput/input, change, or blur — feed them all so the value registers
// no matter which one the form listens to.
export function setNativeValue(el: HTMLInputElement | HTMLTextAreaElement, value: string): void {
  const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
  const setter = Object.getOwnPropertyDescriptor(proto, 'value')?.set
  const keyInit = { bubbles: true, cancelable: true, key: value.slice(-1) || 'a' }
  el.focus({ preventScroll: true })
  el.dispatchEvent(new KeyboardEvent('keydown', keyInit))
  setter?.call(el, value)
  ;(el as unknown as Tracked)._valueTracker?.setValue('')
  el.dispatchEvent(new InputEvent('beforeinput', { bubbles: true, cancelable: true, inputType: 'insertText', data: value }))
  el.dispatchEvent(new InputEvent('input', { bubbles: true, composed: true, inputType: 'insertText', data: value }))
  el.dispatchEvent(new KeyboardEvent('keyup', keyInit))
  el.dispatchEvent(new Event('change', { bubbles: true }))
  el.blur()
}

export function setSelectValue(el: HTMLSelectElement, wanted: string): boolean {
  const target = wanted.toLowerCase().trim()
  let chosen: HTMLOptionElement | null = null
  for (const opt of Array.from(el.options)) {
    const text = opt.textContent?.toLowerCase().trim() ?? ''
    const val = opt.value.toLowerCase().trim()
    if (text === target || val === target) {
      chosen = opt
      break
    }
    if (!chosen && target.length >= 3 && text.length >= 3 && (text.includes(target) || target.includes(text))) chosen = opt
  }
  if (!chosen) return false
  const setter = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value')?.set
  el.focus({ preventScroll: true })
  setter?.call(el, chosen.value)
  ;(el as unknown as Tracked)._valueTracker?.setValue('')
  el.dispatchEvent(new Event('input', { bubbles: true }))
  el.dispatchEvent(new Event('change', { bubbles: true }))
  el.blur()
  return true
}

export function setRadioValue(group: HTMLInputElement[], wanted: string): boolean {
  const target = wanted.toLowerCase().trim()
  const yes = /^(yes|true|y)$/i.test(target)
  const no = /^(no|false|n)$/i.test(target)
  for (const radio of group) {
    const lab = labelFor(radio).toLowerCase().trim()
    const val = radio.value.toLowerCase().trim()
    const hit =
      lab === target ||
      val === target ||
      (yes && /^yes\b/.test(lab)) ||
      (no && /^no\b/.test(lab)) ||
      (!!lab && lab.includes(target))
    if (hit) {
      radio.click()
      radio.dispatchEvent(new Event('change', { bubbles: true }))
      return true
    }
  }
  return false
}

export function attachFile(el: HTMLInputElement, bytes: Uint8Array, fileName: string): void {
  const file = new File([bytes as BlobPart], fileName, { type: 'application/pdf' })
  const dt = new DataTransfer()
  dt.items.add(file)
  el.files = dt.files
  el.dispatchEvent(new Event('input', { bubbles: true }))
  el.dispatchEvent(new Event('change', { bubbles: true }))
}
