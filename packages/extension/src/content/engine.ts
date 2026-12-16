import { FillState } from '../lib/messaging'
import { matchQuestion } from '../lib/questions'
import { Adapter, findFormRoot } from './adapters'
import { selectComboboxOption } from './combobox'
import {
  FormField,
  attachFile,
  collectFields,
  fileFieldRole,
  setNativeValue,
  setRadioValue,
  setSelectValue,
} from './fields'
import { COVER_LETTER_FILE_RE, DEMOGRAPHIC_RE, isDirectQuestion, profileValueFor } from './profileMap'
import { chooseCity, cityPicker } from './location'
import { alreadyFilled, readFieldValue } from './read'

export type FillSource = 'profile' | 'bank' | 'resume'

export interface FillResult {
  filled: { field: FormField; source: FillSource; value: string; bankAnswerId?: string }[]
  unknown: FormField[] // needs the user (captured to pending questions)
  resumeFields: FormField[] // file inputs wanting a CV
  skipped: FormField[] // demographic/consent fields we never auto-touch
}

export const isLetterField = (field: FormField) =>
  (field.kind === 'textarea' || field.kind === 'text') &&
  (COVER_LETTER_FILE_RE.test(field.label) || COVER_LETTER_FILE_RE.test(field.el.name) || COVER_LETTER_FILE_RE.test(field.el.id))

export function fitsLetter(field: FormField, letter: string): boolean {
  if (!letter.trim() || DEMOGRAPHIC_RE.test(field.label) || alreadyFilled(field)) return false
  if (/\b(url|link|filename)\b/i.test(field.label)) return false
  if (field.kind !== 'textarea' && (field.kind !== 'text' || /[\r\n]/.test(letter))) return false
  const max = field.el.getAttribute('maxlength')
  return max === null || letter.length <= Number(max)
}

// A phone country is independent of the applicant's home country. Leave both
// parts of a split widget alone, even when its preset prefix looks correct.
function isPhone({ el, label, kind }: FormField): boolean {
  return kind === 'tel' || el.autocomplete === 'tel' ||
    /phone|mobile|telefon|telefoon|téléphone|contact[\s_-]*number/i.test([el.name, el.id, label].join(' '))
}

function splitPhone(field: FormField): boolean {
  const { el, label } = field
  const code = /(?:dial(?:ing)?|country|calling)[\s_-]*code|phone[\s_-]*prefix/i
  if (/\btel-/.test(el.autocomplete) || code.test([el.name, el.id].join(' '))) return true
  if (code.test(label) && (field.kind === 'select' || field.kind === 'combobox' || !isPhone(field) ||
    /^(?:phone|mobile)\s+(?:(?:country|calling|dial)\s+code|prefix)\W*$/i.test(label.trim()))) return true
  const wrapper = '.phone-input__country, .intl-tel-input, .iti, [id^="Shared::Form::Phonenumberinput-"], crux-phone-component, .react-tel-input, .PhoneInput, spl-phone-field, .c-spl-phone-field-input'
  if (el.closest(wrapper)) return true
  const root = el.getRootNode()
  if (root instanceof ShadowRoot && root.host.closest(wrapper)) return true
  if (!isPhone(field)) return false

  // Rippling and Zoho use ordinary text controls next to a separate prefix.
  // Don't rely on their generated class names or on a visible country flag.
  if (el.ownerDocument.location?.hostname === 'ats.rippling.com') return true
  let group = el.parentElement
  for (let i = 0; group && i < 5 && !group.matches('form, body'); i++, group = group.parentElement) {
    for (const other of group.querySelectorAll('select, [role="combobox"], [aria-haspopup="listbox"], [autocomplete="tel-country-code"], button')) {
      if (other === el) continue
      const name = [other.id, other.getAttribute('name'), other.getAttribute('aria-label'), other.getAttribute('title')].join(' ')
      if (code.test(name) || /\+\s*\d{1,4}\b/.test([name, other.textContent, other.getAttribute('value')].join(' '))) return true
    }
  }
  return false
}

/** `skip`: fields never to touch here (batch apply: ones its plan marks demographic). */
export async function fillForm(
  adapter: Adapter,
  state: FillState,
  root: ParentNode = findFormRoot(adapter),
  skip?: Set<Element>,
): Promise<FillResult> {
  const fields = collectFields(root)
  const result: FillResult = { filled: [], unknown: [], resumeFields: [], skipped: [] }
  // File inputs that name neither a CV nor a cover letter. A form with exactly
  // one file input and no wording at all is asking for a CV; a form with
  // several is ambiguous, and guessing there risks putting the CV in a slot
  // meant for something else.
  const unnamedFiles: FormField[] = []

  for (const field of fields) {
    const label = field.label

    if (field.kind === 'file') {
      const role = fileFieldRole(field.el as HTMLInputElement, label)
      if (role === 'cover-letter') continue // never auto-attach cover letters
      if (role === 'resume') result.resumeFields.push(field)
      else unnamedFiles.push(field)
      continue
    }

    if (DEMOGRAPHIC_RE.test(label) || skip?.has(field.el)) {
      // EEO/demographic surveys: the user answers these by hand, once per form.
      result.skipped.push(field)
      continue
    }

    // Don't offer the incomplete local number to the bank or the AI either.
    if (alreadyFilled(field) || splitPhone(field)) continue

    if (cityPicker(field.el)) {
      const value = await chooseCity(field, state.profile.identity)
      if (value) result.filled.push({ field, source: 'profile', value })
      continue
    }

    // A batch fills its own prepared letter separately. When filling a
    // single page, Free reuses the saved letter exactly, never a bank answer.
    if (isLetterField(field)) {
      const letter = state.profile.coverLetter
      if (!skip && !state.pro && letter && fitsLetter(field, letter) && await applyValue(field, letter)) {
        result.filled.push({ field, source: 'profile', value: letter })
      } else {
        result.unknown.push(field)
      }
      continue
    }

    // 1) Deterministic profile mapping.
    const profileValue = profileValueFor(label, state.profile, field.kind)
    const max = field.el.getAttribute('maxlength')
    if (profileValue && (max == null || profileValue.length <= Number(max)) && (await applyValue(field, profileValue))) {
      result.filled.push({ field, source: 'profile', value: profileValue })
      continue
    }

    // 2) Exact saved factual answers only. Prose always goes through AI.
    const match = label.length > 4 && field.kind !== 'textarea' ? matchQuestion(label, state.answerBank) : null
    const saved = match && (isDirectQuestion(label) ? match.answer.answer : match.answer.polished ?? match.answer.answer)
    if (match && saved && (max == null || saved.length <= Number(max)) && (await applyValue(field, saved))) {
      result.filled.push({
        field,
        source: 'bank',
        value: saved,
        bankAnswerId: match.answer.id,
      })
      continue
    }

    // 3) Unknown -> the learning loop. Only capture real questions, not
    // unlabeled decorative inputs, and not a field the site already answered.
    if (label.length > 4 && field.kind !== 'checkbox' && !readFieldValue(field)) {
      result.unknown.push(field)
    }
  }

  if (result.resumeFields.length === 0 && unnamedFiles.length === 1) {
    result.resumeFields.push(unnamedFiles[0])
  }

  return result
}

export async function applyValue(field: FormField, value: string): Promise<boolean> {
  try {
    if (splitPhone(field) || cityPicker(field.el)) return false
    if (isPhone(field) && ['tel', 'text', 'number'].includes(field.kind) && /^\+?[\d\s().-]+$/.test(value.trim())) {
      const input = field.el as HTMLInputElement
      if (input.maxLength >= 0 && value.length > input.maxLength) return false
      if (field.kind === 'number' && !/^\d+$/.test(value)) return false
      const previous = input.value
      setNativeValue(input, value)
      // Masks can reformat a number but must not drop digits or its '+'.
      const digits = (s: string) => s.replace(/[\s().-]/g, '')
      if (digits(input.value) === digits(value)) return true
      setNativeValue(input, previous)
      return false
    }
    switch (field.kind) {
      case 'select':
        return setSelectValue(field.el as HTMLSelectElement, value)
      // Setting .value does nothing on these — the component owns its state,
      // so the option has to be clicked the way a person would.
      case 'combobox':
        return selectComboboxOption(field.el, value)
      case 'radio':
        return field.radioGroup ? setRadioValue(field.radioGroup, value) : false
      case 'checkbox': {
        // Only a clear yes/no: anything else leaves the box as it is.
        const v = value.trim()
        const wantChecked = /^(yes|true|y|1|checked|on)$/i.test(v) ? true : /^(no|false|n|0|unchecked|off)$/i.test(v) ? false : null
        if (wantChecked === null) return false
        const box = field.el as HTMLInputElement
        if (box.checked !== wantChecked) box.click()
        return true
      }
      case 'number': {
        const num = value.replace(/[^\d.]/g, '')
        if (!num) return false
        setNativeValue(field.el as HTMLInputElement, num)
        return true
      }
      default:
        setNativeValue(field.el as HTMLInputElement | HTMLTextAreaElement, value)
        return true
    }
  } catch {
    return false
  }
}

export function attachResume(field: FormField, base64: string, fileName: string): boolean {
  try {
    const binary = atob(base64)
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
    attachFile(field.el as HTMLInputElement, bytes, fileName)
    return true
  } catch {
    return false
  }
}

export function fieldContext(field: FormField, adapterName: string): string {
  return [field.kind, field.required ? 'required' : 'optional', adapterName].join(', ')
}

export function watchSubmit(adapter: Adapter, onSubmit: () => void): void {
  const handler = (ev: Event) => {
    const target = ev.target as HTMLElement | null
    if (!target) return
    const btn = target.closest(adapter.submitSelectors.join(','))
    if (btn) onSubmit()
  }
  document.addEventListener('click', handler, true)
}
