// Reading what a form field holds right now, the way a person would read it.
// Shared by the on-page panel (banking answers typed into the form) and batch
// apply (what was in the form when the person pressed submit).

import { comboboxValue } from './combobox'
import { FormField, labelFor } from './fields'

const PLACEHOLDER = /^(select|choose|please select|pick one|--)/i

/** The field's current answer as text; "" when it has none. */
export function readFieldValue(field: FormField): string {
  // A custom dropdown keeps its answer in component state, not in .value —
  // reading the element directly always returns "".
  if (field.kind === 'combobox') return comboboxValue(field.el)
  if (field.radioGroup) {
    const checked = field.radioGroup.find((r) => r.checked)
    return checked ? labelFor(checked) || checked.value : ''
  }
  const el = field.el
  if (el instanceof HTMLInputElement && el.type === 'checkbox') return el.checked ? 'Yes' : ''
  if (el instanceof HTMLInputElement && el.type === 'file') return ''
  if (el instanceof HTMLSelectElement) {
    // A selected placeholder is not an answer ("Select...", "Choose one", empty value).
    if (!el.value) return ''
    const text = el.selectedOptions[0]?.textContent?.trim() || el.value
    return PLACEHOLDER.test(text) ? '' : text
  }
  return el.value.trim()
}

/**
 * The field holds something other than the page's own default: the person's
 * answer, or one we filled. For choices, a site default (a select's first
 * option, a pre-checked radio) doesn't count, so a prepared or
 * profile answer still goes in over it. Shared by the on-page fill and
 * batch apply so the two agree.
 */
export function alreadyFilled(field: FormField): boolean {
  // Its .value is always "": the component keeps the answer, with no HTML default.
  if (field.kind === 'combobox') return comboboxValue(field.el) !== ''
  if (field.radioGroup) return field.radioGroup.some((r) => r.checked !== r.defaultChecked)
  const el = field.el
  if (el instanceof HTMLInputElement && el.type === 'checkbox') return el.checked !== el.defaultChecked
  if (el instanceof HTMLInputElement && el.type === 'file') return !!el.files?.length
  if (el instanceof HTMLSelectElement) {
    if (!el.value) return false
    const options = [...el.options]
    const def = el.multiple ? -1 : Math.max(0, options.findIndex((o) => o.defaultSelected))
    return el.multiple ? options.some((o) => o.selected !== o.defaultSelected) : el.selectedIndex !== def
  }
  // Text: any value counts (a person's value survives a form the site re-rendered).
  return el.value.trim() !== ''
}
