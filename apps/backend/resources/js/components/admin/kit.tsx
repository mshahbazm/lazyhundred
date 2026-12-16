/**
 * The admin area's building blocks: numbers and dates in the reader's language, the page header, the
 * filters (their values live in the page's URL, filters.ts; the list pages themselves are list-page.tsx),
 * panels, and label–value fields for detail pages. Dense on purpose: staff scan these.
 */
import { Loader2Icon, SearchIcon } from 'lucide-react'
import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { useLocale, useT } from '@/i18n'
import { cn } from '@/lib/cn'
import type { UserRow } from '@/types/admin'

// ── Numbers and dates ──

export function useFormat() {
  const { locale } = useLocale()
  return useMemo(() => {
    const number = new Intl.NumberFormat(locale)
    const percent = new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 1 })
    const date = new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short', year: 'numeric' })
    const dateTime = new Intl.DateTimeFormat(locale, {
      day: 'numeric',
      month: 'short',
      hour: '2-digit',
      minute: '2-digit',
    })
    const time = new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' })
    const relative = new Intl.RelativeTimeFormat(locale, { numeric: 'auto', style: 'short' })
    const month = new Intl.DateTimeFormat(locale, { month: 'short', year: 'numeric', timeZone: 'UTC' })
    return {
      n: (v: number | null | undefined) => (v == null ? '—' : number.format(v)),
      pct: (v: number | null | undefined) => (v == null ? '—' : percent.format(v)),
      date: (iso: string | null | undefined) => (iso ? date.format(new Date(iso)) : '—'),
      dateTime: (iso: string | null | undefined) => (iso ? dateTime.format(new Date(iso)) : '—'),
      time: (iso: string) => time.format(new Date(iso)),
      month: (day: string) => month.format(new Date(`${day}T00:00:00Z`)),
      /** "3 hr. ago", "in 2 days": the nearest whole unit. */
      ago: (iso: string | null | undefined) => {
        if (!iso) return '—'
        const s = (new Date(iso).getTime() - Date.now()) / 1000
        const [v, unit] =
          Math.abs(s) < 3600
            ? [s / 60, 'minute']
            : Math.abs(s) < 86_400
              ? [s / 3600, 'hour']
              : Math.abs(s) < 86_400 * 60
                ? [s / 86_400, 'day']
                : [s / (86_400 * 30), 'month']
        return relative.format(Math.round(v), unit as Intl.RelativeTimeFormatUnit)
      },
      /** Micro-dollars as dollars. */
      usd: (micro: number | null | undefined) =>
        micro == null
          ? '—'
          : new Intl.NumberFormat(locale, {
              style: 'currency',
              currency: 'USD',
              maximumFractionDigits: micro < 1_000_000 ? 6 : micro < 10_000_000 ? 4 : 2,
            }).format(micro / 1_000_000),
      money: (amount: number | null, currency: string) =>
        amount == null
          ? '—'
          : new Intl.NumberFormat(locale, { style: 'currency', currency, maximumFractionDigits: 0 }).format(amount),
    }
  }, [locale])
}

/** A code as the API spells it ("smart_recruiters", "healthcare") made readable, for values with no words of their own. */
export const humanize = (code: string) => {
  const words = code.replace(/[_-]+/g, ' ')
  // A code in capitals (FULL_TIME, YEAR) reads as words, not shouted.
  const plain = words === words.toUpperCase() ? words.toLowerCase() : words
  return plain.replace(/^./, (c) => c.toUpperCase())
}

/** A code in the words the dashboard already has for it (job categories, plans, statuses), else made readable. */
export const wordFor = (words: Readonly<Record<string, string>>, code: string) => words[code] ?? humanize(code)

// ── Filters (the bar is ListPage's, list-page.tsx) ──

/** A search box that commits on Enter or when it loses focus (each commit is one request). */
export function SearchField({
  value,
  onChange,
  placeholder,
  className,
}: {
  value?: string
  onChange: (v: string | undefined) => void
  placeholder: string
  className?: string
}) {
  const t = useT()
  const [text, setText] = useState(value ?? '')
  useEffect(() => setText(value ?? ''), [value])
  const commit = () => {
    const next = text.trim() || undefined
    if (next !== value) onChange(next)
  }
  return (
    <form
      role="search"
      className={cn('relative w-56 sm:w-64', className)}
      onSubmit={(e) => {
        e.preventDefault()
        commit()
      }}
    >
      <SearchIcon
        className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
        aria-hidden="true"
      />
      <Input
        type="search"
        aria-label={t.admin.common.search}
        placeholder={placeholder}
        value={text}
        onChange={(e) => setText(e.target.value)}
        onBlur={commit}
        className="pl-8"
      />
    </form>
  )
}

/** A filter named on its left, one line tall, so the bar stays a single dense row. */
export function FilterField({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="flex items-center gap-1.5 text-xs whitespace-nowrap text-muted-foreground">
      {label}
      {children}
    </label>
  )
}

export function SelectFilter<T extends string>({
  label,
  value,
  options,
  onChange,
  anyLabel,
}: {
  label: string
  value?: T
  options: readonly { value: T; label: string }[]
  onChange: (v: T | undefined) => void
  /** The empty choice; leave out for a filter that always has a value. */
  anyLabel?: string
}) {
  return (
    <FilterField label={label}>
      <NativeSelect
        value={value ?? ''}
        onChange={(e) => onChange((e.target.value || undefined) as T | undefined)}
        className="text-foreground"
      >
        {anyLabel !== undefined && <NativeSelectOption value="">{anyLabel}</NativeSelectOption>}
        {options.map((o) => (
          <NativeSelectOption key={o.value} value={o.value}>
            {o.label}
          </NativeSelectOption>
        ))}
      </NativeSelect>
    </FilterField>
  )
}

/** A yes / no / either filter. */
export function YesNoFilter({
  label,
  value,
  onChange,
}: {
  label: string
  value?: boolean
  onChange: (v: boolean | undefined) => void
}) {
  const t = useT()
  return (
    <SelectFilter
      label={label}
      value={value === undefined ? undefined : value ? 'true' : 'false'}
      options={[
        { value: 'true', label: t.admin.common.yes },
        { value: 'false', label: t.admin.common.no },
      ]}
      anyLabel={t.admin.common.any}
      onChange={(v) => onChange(v === undefined ? undefined : v === 'true')}
    />
  )
}

// ── Page parts ──

export function PageHeader({
  title,
  description,
  actions,
  className,
}: {
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
  className?: string
}) {
  return (
    <header className={cn('mb-8 flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between', className)}>
      <div className="min-w-0 space-y-1.5">
        <h1 className="text-2xl font-semibold tracking-tight text-balance">{title}</h1>
        {description && <p className="max-w-prose text-sm text-muted-foreground">{description}</p>}
      </div>
      {actions && <div className="flex shrink-0 flex-wrap gap-2">{actions}</div>}
    </header>
  )
}

export function EmptyState({
  icon,
  title,
  description,
  className,
}: {
  icon?: ReactNode
  title: ReactNode
  description?: ReactNode
  className?: string
}) {
  return (
    <div
      className={cn(
        'flex flex-col items-center gap-3 rounded-xl border border-dashed px-6 py-12 text-center',
        className,
      )}
    >
      {icon && (
        <div className="grid size-11 place-items-center rounded-xl bg-brand-soft text-brand-strong [&_svg]:size-5">
          {icon}
        </div>
      )}
      <div className="space-y-1">
        <p className="font-medium">{title}</p>
        {description && <p className="mx-auto max-w-sm text-sm text-muted-foreground">{description}</p>}
      </div>
    </div>
  )
}

export function Spinner({ className }: { className?: string }) {
  return <Loader2Icon className={cn('size-4 animate-spin', className)} aria-hidden="true" />
}

// ── Panels ──

export function Panel({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cn('overflow-hidden rounded-xl border bg-card', className)}>{children}</div>
}

/** A titled block on a detail page. */
export function Block({
  title,
  description,
  actions,
  children,
  className,
}: {
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <section className={cn('space-y-3', className)}>
      <div className="flex flex-wrap items-end justify-between gap-2">
        <div className="space-y-0.5">
          <h2 className="text-sm font-semibold">{title}</h2>
          {description && <p className="max-w-prose text-xs text-muted-foreground">{description}</p>}
        </div>
        {actions}
      </div>
      {children}
    </section>
  )
}

/** Label–value pairs in two columns on wide screens. */
export function Fields({ children, className }: { children: ReactNode; className?: string }) {
  return <dl className={cn('grid gap-x-8 gap-y-0 sm:grid-cols-2', className)}>{children}</dl>
}

export function Field({
  label,
  children,
  mono,
  wide,
}: {
  label: ReactNode
  children: ReactNode
  mono?: boolean
  wide?: boolean
}) {
  const empty =
    children === null || children === undefined || children === '' || (Array.isArray(children) && children.length === 0)
  return (
    <div
      className={cn('flex min-w-0 items-baseline gap-3 border-b border-dashed py-2 text-sm', wide && 'sm:col-span-2')}
    >
      <dt className="w-40 shrink-0 text-xs text-muted-foreground">{label}</dt>
      <dd
        className={cn(
          'min-w-0 flex-1 break-words',
          mono && 'font-mono text-[0.8rem]',
          empty && 'text-muted-foreground',
        )}
      >
        {empty ? '—' : children}
      </dd>
    </div>
  )
}

/** Small neutral chips for codes (ATS ids, countries). */
export function Chips({ values, max = 4 }: { values: readonly string[]; max?: number }) {
  if (!values.length) return <span className="text-muted-foreground">—</span>
  const shown = values.slice(0, max)
  return (
    <span className="inline-flex flex-wrap gap-1">
      {shown.map((v) => (
        <span key={v} className="rounded bg-tint px-1.5 py-px font-mono text-[0.7rem] text-muted-foreground">
          {v}
        </span>
      ))}
      {values.length > max && <span className="text-[0.7rem] text-muted-foreground">+{values.length - max}</span>}
    </span>
  )
}

/** A board's or job's state as a dot and a word: green when healthy, amber when not, red when gone. */
export function StateDot({ tone, children }: { tone: 'good' | 'warn' | 'bad' | 'quiet'; children: ReactNode }) {
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
      <span
        aria-hidden="true"
        className={cn(
          'size-1.5 rounded-full',
          tone === 'good' && 'bg-success',
          tone === 'warn' && 'bg-warning',
          tone === 'bad' && 'bg-destructive',
          tone === 'quiet' && 'bg-muted-foreground/50',
        )}
      />
      {children}
    </span>
  )
}

/** The company's logo, or its first letter on a tile when it has none (or it fails to load). */
export function CompanyMark({
  name,
  logoUrl,
  size = 'sm',
}: {
  name: string
  logoUrl: string | null
  size?: 'sm' | 'lg'
}) {
  const box = size === 'lg' ? 'size-12 rounded-xl text-lg' : 'size-7 rounded-md text-xs'
  return (
    <span
      className={`relative grid shrink-0 place-items-center overflow-hidden border bg-tint font-semibold text-muted-foreground ${box}`}
    >
      {name.slice(0, 1).toUpperCase()}
      {logoUrl && (
        <img
          src={logoUrl}
          alt=""
          loading="lazy"
          referrerPolicy="no-referrer"
          className="absolute inset-0 size-full bg-background object-contain p-0.5"
          onError={(e) => e.currentTarget.remove()}
        />
      )}
    </span>
  )
}

/** Effective access and, for a subscription, its billing interval. */
export function PlanLabel({ user }: { user: UserRow }) {
  const t = useT()
  const { plan, interval, planExpiresAt } = user
  return (
    <span className={cn('text-xs', plan === 'free' && 'text-muted-foreground')}>
      {t.settings.plans[plan]}
      {interval && <> · {t.settings.intervals[interval]}</>}
      {plan === 'free' && planExpiresAt && Date.parse(planExpiresAt) <= Date.now() && (
        <>
          {' '}
          ({t.settings.plans.pro} {t.admin.users.lapsed})
        </>
      )}
    </span>
  )
}

// ── Countries ──

// Groupings and retired codes the runtime also names (EU, UN, "Unknown Region"…).
const NOT_COUNTRIES = new Set('AN BU CS DD DY EU EZ FX HV NH QO QU RH SU TP UK UN VD XA XB YD YU ZR ZZ'.split(' '))

/** Every country as a filter option, named by the browser in the reader's language (no table to translate). */
export function useCountryOptions(): { value: string; label: string }[] {
  const { locale } = useLocale()
  return useMemo(() => {
    let names: Intl.DisplayNames
    try {
      names = new Intl.DisplayNames([locale, 'en'], { type: 'region' })
    } catch {
      names = new Intl.DisplayNames(['en'], { type: 'region' })
    }
    const list: { value: string; label: string }[] = []
    for (let a = 65; a < 91; a++)
      for (let b = 65; b < 91; b++) {
        const code = String.fromCharCode(a, b)
        if (NOT_COUNTRIES.has(code)) continue
        let name: string | undefined
        try {
          name = names.of(code)
        } catch {
          // Not a region code the runtime knows.
        }
        if (name && name !== code) list.push({ value: code, label: name })
      }
    return list.sort((x, y) => x.label.localeCompare(y.label, locale))
  }, [locale])
}
