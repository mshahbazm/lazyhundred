// Job facts in the reader's language: pay, places, who can apply, how long ago.
import type { JobPlace, JobSalary, JobSummary } from '@/types/jobs'
import { useMemo } from 'react'
import { useLocale, useT } from '@/i18n'
import { shortDate } from '@/lib/format'

export type JobFormat = ReturnType<typeof useJobFormat>

export function useJobFormat() {
  const t = useT().jobs
  const { locale } = useLocale()
  return useMemo(() => {
    const names = (type: 'region' | 'language') => {
      let display: Intl.DisplayNames | null = null
      try {
        display = new Intl.DisplayNames([locale], { type })
      } catch {
        // An old browser: codes as they are.
      }
      return (code: string) => {
        try {
          return display?.of(code) ?? code
        } catch {
          return code
        }
      }
    }
    const regionName = names('region')
    const relative = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
    const numbers = new Intl.NumberFormat(locale)
    const number = (n: number) => numbers.format(n)

    /** "Lahore, Pakistan", "Berlin", "Germany". */
    const place = (p: JobPlace) =>
      [p.addressLocality, p.addressCountry ? regionName(p.addressCountry) : p.addressRegion].filter(Boolean).join(', ')

    /** A country code or a region token (WORLDWIDE, EUROPE, …) in words. */
    const applicantPlace = (token: string) =>
      token === 'WORLDWIDE'
        ? t.worldwide
        : /^[A-Z]{2}$/.test(token)
          ? regionName(token)
          : (t.regions[token as keyof typeof t.regions] ?? token)

    return {
      locale,
      number,
      regionName,
      languageName: names('language'),
      /** "PKR 250,000", "$40,000". */
      money: (n: number, currency: string) => {
        try {
          return new Intl.NumberFormat(locale, { style: 'currency', currency, maximumFractionDigits: 0 }).format(n)
        } catch {
          return `${currency} ${number(n)}`
        }
      },
      workplace: (w: JobSummary['workplaceType']) => (w ? t.workplaces[w] : null),
      /** "$40K–60K/yr", "€25/hr"; null when the job names no pay. */
      salary: (s: JobSalary | null) => {
        if (!s || (s.min == null && s.max == null)) return null
        const compact = s.unit === 'YEAR' || (s.max ?? s.min ?? 0) >= 10_000
        let fmt: (n: number) => string
        try {
          const nf = new Intl.NumberFormat(locale, {
            style: s.currency ? 'currency' : 'decimal',
            currency: s.currency ?? undefined,
            maximumFractionDigits: compact ? 1 : 0,
            notation: compact ? 'compact' : 'standard',
          })
          fmt = (n) => nf.format(n)
        } catch {
          fmt = (n) => `${s.currency ?? ''} ${number(n)}`.trim()
        }
        const range =
          s.min != null && s.max != null && s.min !== s.max ? `${fmt(s.min)}–${fmt(s.max)}` : fmt((s.max ?? s.min)!)
        return s.unit ? `${range}${t.per[s.unit]}` : range
      },
      /** "today", "3 days ago"; past a month, the date ("8 Dec", "8 Dec 2025"). */
      age: (hours: number) => {
        if (hours < 1) return t.ago.today
        return hours < 24 ? relative.format(-hours, 'hour') : relative.format(-Math.floor(hours / 24), 'day')
      },
      ago: (iso: string) => {
        const days = Math.floor((Date.now() - Date.parse(iso)) / 86_400_000)
        if (days > 30) return shortDate(locale, iso)
        return days <= 0 ? t.ago.today : days === 1 ? t.ago.yesterday : t.ago.days(days)
      },
      /** "8 December 2026". */
      date: (iso: string) => new Intl.DateTimeFormat(locale, { dateStyle: 'long' }).format(new Date(iso)),
      place,
      /** The job's first place, and how many more it has. */
      places: (job: Pick<JobSummary, 'locations'>) => {
        const shown = job.locations.map(place).filter(Boolean)
        if (!shown.length) return null
        return shown.length === 1 ? shown[0]! : t.morePlaces(shown[0]!, shown.length - 1)
      },
      applicantPlace,
      /** Who can apply, short: "Pakistan can apply" when it names their country, "Worldwide", or the first place. */
      whoCanApply: (tokens: string[], country?: string) => {
        if (!tokens.length) return null
        if (country && tokens.includes(country)) return t.canApply(regionName(country))
        if (tokens.includes('WORLDWIDE')) return t.worldwide
        return t.canApply(applicantPlace(tokens[0]!))
      },
    }
  }, [locale, t])
}

/** True for a job posted in the last two days (the date the row shows: posted, else when we found it). */
export const isNew = (job: Pick<JobSummary, 'datePosted' | 'firstSeenAt'>) =>
  Date.now() - Date.parse(job.datePosted ?? job.firstSeenAt) < 48 * 3_600_000
