import type { JobSalary, JobSalaryUnit } from '@/types/jobs'

export function formatPay(s: JobSalary | null, locale: string, per: Record<JobSalaryUnit, string>) {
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
    fmt = (n) => `${s.currency ?? ''} ${new Intl.NumberFormat(locale).format(n)}`.trim()
  }
  const range =
    s.min != null && s.max != null && s.min !== s.max ? `${fmt(s.min)}–${fmt(s.max)}` : fmt((s.max ?? s.min)!)
  return s.unit ? `${range}${per[s.unit]}` : range
}
