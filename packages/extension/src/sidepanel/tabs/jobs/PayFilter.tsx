// The pay filter: any, only jobs that show pay, or at least an amount in a
// currency an hour / a month / a year; and the filter in words for its chip.

import { useEffect, useState } from 'react'
import { useContent } from '../../../i18n'
import { currencyOfCountry } from '@lazyhundred/shared/currency'
import { defaultPayCurrency, minPayCurrency } from '../../../lib/jobQuery'
import { type JobFilterPrefs, type JobPayUnit, type JobSearch, MAX_MIN_PAY } from '../../../lib/types'
import { FilterSection, Input, Segments, Select } from '../../ui'
import type { Format, JobsT } from './format'

export type SetPrefs = (next: JobFilterPrefs) => void

/** Where "At least" starts in each unit. */
const PAY_START: Record<JobPayUnit, number> = { HOUR: 5, MONTH: 1000, YEAR: 40_000 }
/** Offered besides the person's own country's currency: what most remote jobs pay in. */
const COMMON_CURRENCIES = ['USD', 'EUR', 'GBP']

/** The pay filter in words ("Shows pay", "PKR 250,000+ a month"), or null when off. */
export function payLabel(search: JobSearch | undefined, prefs: JobFilterPrefs, t: JobsT, fmt: Format): string | null {
  const mp = prefs.minPay
  if (!mp) return prefs.hasPay ? t.payOptions.stated : null
  return t.payCustom(fmt.money(mp.amount, minPayCurrency(search, prefs, mp)), mp.unit)
}

/** Words after a number that multiply it ("50k", "2 lakh"). */
const MULTIPLIERS: Record<string, number> = { k: 1e3, m: 1e6, lakh: 1e5, lakhs: 1e5, lac: 1e5, lacs: 1e5, crore: 1e7, crores: 1e7 }

/**
 * A typed minimum pay as a whole number within what the API takes, or null
 * when it can't be read (the box then goes back to the previous amount).
 * Symbols and spaces are ignored. Digits may be grouped ("1,000", "1,00,000",
 * "40.000"): a last "." or "," before anything but exactly three digits starts
 * a fraction ("12.5", "1.000,50"). A k, m, lakh / lac or crore after the
 * number multiplies it, fraction included ("50k", "1.5 M", "2 lakh"); the
 * fraction of the result is dropped. Any other letters: null.
 */
export function parseWholeAmount(text: string): number | null {
  const match = /^([\d.,]*\d[\d.,]*)(\p{L}*)$/u.exec(text.toLowerCase().replace(/[^\p{L}\d.,]/gu, ''))
  if (!match) return null
  const multiplier = match[2] ? MULTIPLIERS[match[2]] : 1
  if (!multiplier) return null
  const parts = match[1]!.split(/[.,]/)
  const last = parts[parts.length - 1]!
  const fraction = parts.length > 1 && last.length !== 3
  const whole = (fraction ? parts.slice(0, -1) : parts).join('') || '0'
  const amount = Math.floor(Number(`${whole}.${fraction ? last || '0' : '0'}`) * multiplier + 1e-9)
  return amount > 0 ? Math.min(amount, MAX_MIN_PAY) : null
}

/** Pay: any, only jobs that show pay, or at least an amount in a currency an hour / a month / a year. */
export function PayFilter({ search, prefs, setPrefs }: { search: JobSearch | undefined; prefs: JobFilterPrefs; setPrefs: SetPrefs }) {
  const t = useContent('jobs')
  const mode = prefs.minPay ? 'min' : prefs.hasPay ? 'stated' : 'any'
  const [text, setText] = useState(prefs.minPay ? String(prefs.minPay.amount) : '')
  useEffect(() => setText(prefs.minPay ? String(prefs.minPay.amount) : ''), [prefs.minPay])

  const commit = () => {
    const amount = parseWholeAmount(text)
    if (prefs.minPay && amount !== null && amount !== prefs.minPay.amount) setPrefs({ ...prefs, minPay: { ...prefs.minPay, amount } })
    else setText(prefs.minPay ? String(prefs.minPay.amount) : '')
  }
  const currency = prefs.minPay ? minPayCurrency(search, prefs, prefs.minPay) : undefined
  const home = currencyOfCountry(search?.country)
  const currencies = [...new Set([defaultPayCurrency(search, prefs), ...(home ? [home] : []), ...COMMON_CURRENCIES, ...(currency ? [currency] : [])])]

  return (
    <FilterSection title={t.payTitle}>
      <Segments
        value={mode}
        onChange={(m) =>
          setPrefs({
            ...prefs,
            hasPay: m === 'stated',
            minPay: m === 'min' ? (prefs.minPay ?? { amount: PAY_START.MONTH, unit: 'MONTH', currency: defaultPayCurrency(search, prefs) }) : null,
          })
        }
        options={[
          { value: 'any', label: t.payAny },
          { value: 'stated', label: t.payStated },
          { value: 'min', label: t.payMin },
        ]}
      />
      {prefs.minPay && currency && (
        <>
          <div className="flex items-center gap-2">
            <Input
              inputMode="numeric"
              aria-label={t.payAmount}
              className="w-28"
              value={text}
              onChange={(e) => setText(e.target.value)}
              onBlur={commit}
              onKeyDown={(e) => e.key === 'Enter' && commit()}
            />
            <Select
              className="w-24"
              aria-label={t.payCurrency}
              value={currency}
              onChange={(c) => setPrefs({ ...prefs, minPay: { ...prefs.minPay!, currency: c } })}
              options={currencies.map((c) => ({ value: c, label: c }))}
            />
          </div>
          <Segments
            value={prefs.minPay.unit}
            onChange={(unit) => setPrefs({ ...prefs, minPay: { ...prefs.minPay!, amount: PAY_START[unit], unit } })}
            options={(['HOUR', 'MONTH', 'YEAR'] as const).map((u) => ({ value: u, label: t.payUnits[u] }))}
          />
          <p className="m-0 text-[11.5px] leading-snug text-faint">{t.payNote}</p>
        </>
      )}
    </FilterSection>
  )
}
