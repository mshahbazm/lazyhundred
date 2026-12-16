// Formatting for job facts and the jobs screens' shared types.

import type { JobSalary, JobSummary } from '@lazyhundred/shared'
import { useStore } from '../../hooks'
import { resolveLocale, useContent } from '../../../i18n'

export type JobsT = ReturnType<typeof useContent<'jobs'>>
export type Format = ReturnType<typeof useFormat>

/** Formatting for job facts, in the reader's language. */
export function useFormat() {
  const t = useContent('jobs')
  const [settings] = useStore('settings')
  const locale = resolveLocale(settings.locale)
  const displayName = (type: 'region' | 'language', code: string) => {
    try {
      return new Intl.DisplayNames([locale], { type }).of(code) ?? code
    } catch {
      return code
    }
  }
  const regionName = (code: string) => displayName('region', code)
  return {
    regionName,
    languageName: (code: string) => displayName('language', code),
    number: (n: number) => new Intl.NumberFormat(locale).format(n),
    /** An amount in a currency ("PKR 250,000", "$40,000"). */
    money: (n: number, currency: string) => {
      try {
        return new Intl.NumberFormat(locale, { style: 'currency', currency, maximumFractionDigits: 0 }).format(n)
      } catch {
        return `${currency} ${new Intl.NumberFormat(locale).format(n)}`
      }
    },
    workplace: (w: JobSummary['workplaceType']) =>
      w === 'REMOTE' ? t.remoteLabel : w === 'HYBRID' ? t.hybridLabel : w === 'ONSITE' ? t.onsiteLabel : null,
    salary: (s: JobSalary | null) => {
      if (!s || (s.min == null && s.max == null)) return null
      const compact = s.unit === 'YEAR' || (s.max ?? s.min ?? 0) >= 10_000
      let fmt: (n: number) => string
      try {
        const nf = new Intl.NumberFormat(locale, {
          style: 'currency',
          currency: s.currency ?? 'USD',
          maximumFractionDigits: compact ? 1 : 0,
          notation: compact ? 'compact' : 'standard',
        })
        fmt = (n) => nf.format(n)
      } catch {
        fmt = (n) => String(n)
      }
      const range = s.min != null && s.max != null && s.min !== s.max ? `${fmt(s.min)}–${fmt(s.max)}` : fmt((s.max ?? s.min)!)
      return s.unit ? `${range}${t.per[s.unit]}` : range
    },
    age: (hours: number) => {
      if (hours < 1) return t.posted.today
      const relative = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
      return hours < 24 ? relative.format(-hours, 'hour') : relative.format(-Math.floor(hours / 24), 'day')
    },
    posted: (iso: string) => {
      const days = Math.floor((Date.now() - Date.parse(iso)) / 86_400_000)
      if (!Number.isFinite(days)) return ''
      if (days >= 7) return new Intl.DateTimeFormat(locale, {
        month: 'short', day: 'numeric', ...(days >= 365 && { year: 'numeric' }),
      }).format(new Date(iso))
      return days <= 0 ? t.posted.today : days === 1 ? t.posted.yesterday : t.posted.days(days)
    },
    /** "Pakistan can apply" when it names their country, "Worldwide", or the first region. */
    whoCanApply: (tokens: string[], country?: string) => {
      if (!tokens.length) return null
      if (country && tokens.includes(country)) return t.canApply(regionName(country))
      if (tokens.includes('WORLDWIDE')) return t.worldwide
      const first = tokens[0]!
      return t.canApply(/^[A-Z]{2}$/.test(first) ? regionName(first) : first)
    },
  }
}
