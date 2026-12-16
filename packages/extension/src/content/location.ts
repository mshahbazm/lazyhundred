// These pickers discard unconfirmed text on blur. Never pick the first
// result by default: several cities can have the same name.
import type { FormField } from './fields'
import { comboboxValue } from './combobox'

export function cityPicker(el: Element): boolean {
  const host = el.ownerDocument.location?.hostname ?? ''
  return ((host === 'jobs.lever.co' || host === 'jobs.eu.lever.co') && el.matches('input#location-input.location-input')) ||
    (host.endsWith('.greenhouse.io') && el.matches('input#candidate-location[role="combobox"]'))
}

export async function chooseCity(field: FormField, identity: { city?: string; country?: string }): Promise<string | null> {
  const el = field.el
  const city = identity.city?.trim()
  const country = identity.country?.trim().toUpperCase()
  if (!(el instanceof HTMLInputElement) || !city || !country || !/^[A-Z]{2}$/.test(country) || el.value) return null
  // Lever discards plain text on blur and needs a confirmed location ID.
  // Leave that picker to the applicant instead of reporting a false success.
  if (el.id !== 'candidate-location') return null
  const box = el.closest('.field-wrapper')
  const region = new Intl.DisplayNames('en', { type: 'region', fallback: 'none' }).of(country)
  if (!box || !region || comboboxValue(el)) return null

  const write = (value: string) => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(el, value)
    el.dispatchEvent(new InputEvent('input', { bubbles: true, composed: true, inputType: 'insertText', data: value }))
  }
  el.focus({ preventScroll: true })
  write(city)
  el.dispatchEvent(new KeyboardEvent('keyup', { bubbles: true, key: city.slice(-1) }))
  const deadline = Date.now() + 3500
  while (Date.now() < deadline) {
    await new Promise(resolve => setTimeout(resolve, 80))
    if (!el.isConnected || el.ownerDocument.activeElement !== el || el.value !== city) return null
    const options = box.querySelectorAll<HTMLElement>('[role="option"]')
    const matches = [...options].filter(option => {
      if (!option.getClientRects().length || option.getAttribute('aria-disabled') === 'true') return false
      const parts = option.textContent?.split(',').map(part => part.trim().toLowerCase()) ?? []
      return parts[0] === city.toLowerCase() && parts.at(-1) === region.toLowerCase()
    })
    if (matches.length > 1) break
    if (!matches.length) continue
    const option = matches[0]
    const label = option.textContent?.trim()
    option.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
    option.dispatchEvent(new MouseEvent('mouseup', { bubbles: true }))
    option.click()
    el.blur()
    await new Promise(resolve => setTimeout(resolve, 80))
    const value = comboboxValue(el)
    return value && value === label ? value : null
  }
  if (el.value === city) write('')
  el.blur()
  return null
}
