// The extension fills live forms, Go fills prepared forms. Keep exactly the
// same vocabulary for both, independent of the user's interface language.
import vocabulary from '../../../apps/backend/apply/profile-fields.json'
import type { Profile } from './profile'

const words = (s: string) => new Set(s.split(' '))
const linkedin = words(vocabulary.linkedinWords)
const pay = words(vocabulary.payWords)
const wanted = words(vocabulary.wantedWords)
const neutral = words(vocabulary.neutralWords)
const bare = words(vocabulary.bareWords)
const hours = words(vocabulary.hourWords)
const months = words(vocabulary.monthWords)
const years = words(vocabulary.yearWords)
const aliases = new Map(Object.entries(vocabulary.currencyAliases))

function personalLinkedIn(raw?: string): string | undefined {
  const link = raw?.trim()
  if (!link || /\s/.test(link)) return undefined
  const url = /^https?:\/\//i.test(link) ? link : 'https://' + link
  if (/^https?:\/\/(?:[a-z0-9-]+\.)*linkedin\.com\/(?:in|pub)\/[^/?#]+/i.test(url)) return url
}

function fieldText(label: string): string {
  return label.toLowerCase().normalize('NFD').replace(/\p{M}/gu, '')
    .replace(/ł/g, 'l').replace(/ß/g, 'ss')
    .replace(/\bpar\s+an\b/g, 'annuel')
    .replace(/\bus\$/g, ' usd ').replace(/\br\$/g, ' brl ').replace(/€/g, ' eur ').replace(/£/g, ' gbp ')
}

/** Direct facts never use a polished bank answer or AI correction. */
export function isDirectQuestion(label: string): boolean {
  const tokens: string[] = fieldText(label).match(/[a-z]+/g) ?? []
  return tokens.some((word) => word === 'linkedin' || (word !== 'rate' && pay.has(word))) ||
    (tokens.includes('rate') && tokens.some((word) => hours.has(word) || months.has(word) || years.has(word) || wanted.has(word)))
}

/** Labels have to identify a personal URL or a pay expectation in one
 *  unambiguous period. Unfamiliar words can change the question entirely. */
export function profileFieldValue(label: string, p: Profile, kind?: string): string | undefined {
  const text = fieldText(label)
  if (/[\p{Sc}\p{N}]/u.test(text)) return undefined
  const tokens: string[] = text.match(/\p{L}+/gu) ?? []
  if (tokens.includes('linkedin')) {
    if (kind && !['url', 'text', 'textarea'].includes(kind)) return undefined
    return tokens.every((word) => linkedin.has(word)) ? personalLinkedIn(p.links.linkedin) : undefined
  }
  if (kind && !['number', 'text', 'textarea'].includes(kind)) return undefined
  const { salaryCurrency, salaryHourly, salaryMonthly } = p.facts
  const currency = salaryCurrency?.toLowerCase().trim()
  if (!currency || !/^[a-z]{3}$/.test(currency) || !tokens.some((word) => pay.has(word))) return undefined

  // A compound such as "Jahresgehalt" names both the period and the pay.
  const hour = tokens.some((word) => hours.has(word))
  const month = tokens.some((word) => months.has(word))
  const year = tokens.some((word) => years.has(word))
  if (Number(hour) + Number(month) + Number(year) !== 1) return undefined
  const requested = tokens.some((word) => wanted.has(word))
  for (const word of tokens) {
    if (hours.has(word) || months.has(word) || years.has(word) || pay.has(word) || wanted.has(word)) continue
    if (word === currency || aliases.get(word) === currency || bare.has(word)) continue
    if (!requested || !neutral.has(word)) return undefined
  }
  const amount = hour ? salaryHourly : salaryMonthly
  if (!amount || !Number.isFinite(amount) || amount <= 0) return undefined
  return String(year ? Math.round(amount * 1200) / 100 : amount)
}
