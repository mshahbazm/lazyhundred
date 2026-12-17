/**
 * The job filters: the panel with every choice (beside the list on wide screens, in a sheet on
 * small ones), and the filters that are on as removable chips above the list, so none is ever hidden.
 * Frequent choices are buttons. The other rows open the choices directly, with search for long lists.
 * Every change goes straight into the address.
 */
import { Popover } from '@base-ui/react/popover'
import {
  BanknoteIcon,
  BriefcaseBusinessIcon,
  Building2Icon,
  CalendarDaysIcon,
  ChartNoAxesColumnIncreasingIcon,
  CircleEllipsisIcon,
  Globe2Icon,
  HouseIcon,
  InfoIcon,
  LanguagesIcon,
  LayersIcon,
  MapPinIcon,
  MessagesSquareIcon,
  MonitorIcon,
  PanelsTopLeftIcon,
  TimerIcon,
  XIcon,
  type LucideIcon,
} from 'lucide-react'
import { useId, useMemo, useState, type ReactNode } from 'react'
import { PickMany, type PickOption } from '@/components/app/pick'
import { Button } from '@/components/ui/button'
import {
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
  ComboboxTrigger,
} from '@/components/ui/combobox'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { useLocale, useT, type Messages } from '@/i18n'
import { cn } from '@/lib/cn'
import { currencyOfCountry } from '@/lib/currency'
import {
  CATEGORIES,
  COMMON_CURRENCIES,
  EMPLOYMENT_TYPES,
  join,
  MAX_EXPERIENCE,
  PAY_START,
  PAY_UNITS,
  POSTED_WITHIN,
  REGIONS,
  REMOTE_LOCATION,
  SENIORITIES,
  split,
  WORKPLACES,
  type JobsSearch,
  type PayUnit,
} from '@/lib/jobs'
import { countryList, languageList } from '@/lib/places'
import { useJobFormat, type JobFormat } from './format'

export type SetSearch = (patch: Partial<JobsSearch>) => void

type T = Messages['jobs']

// ── The panel ───────────────────────────────────────────────────────────────

export function FilterPanel({
  search,
  set,
  homeCountry,
  duplicates = true,
  hideLocation,
}: {
  search: JobsSearch
  set: SetSearch
  /** The country the person lives in (their profile's job search), first among "I live in". */
  homeCountry?: string
  /** Offer "hide duplicates" (the admin list has no such filter). */
  duplicates?: boolean
  /** The board already shows Job location in its wide header. */
  hideLocation?: boolean
}) {
  const t = useT().jobs
  const { locale } = useLocale()

  const workplace = split(search.workplaceType)
  // Every language by name: what a job is written in, and what a person speaks.
  const languageOptions = useMemo(() => languageList(locale).map((l) => ({ value: l.code, label: l.name })), [locale])

  const fromCountry = search.from ?? homeCountry
  const extra = [
    { value: 'visa', label: t.visaYes },
    { value: 'hideAgencies', label: t.hideAgencies },
    { value: 'marketplaces', label: t.includeMarketplaces },
    { value: 'hideDuplicates', label: t.hideDuplicates },
  ] as const
  const visibleExtra = extra.filter(({ value }) => duplicates || value !== 'hideDuplicates')
  return (
    <div className="[&>fieldset]:mb-1 [&>fieldset]:border-b">
      {!hideLocation && (
        <Group icon={MapPinIcon} title={t.locationTitle}>
          <LocationFilter search={search} set={set} />
        </Group>
      )}

      <Group icon={MonitorIcon} title={t.workplaceTitle} quiet>
        <div className="grid grid-cols-3 gap-1.5">
          {WORKPLACES.map((value) => {
            const Icon = workplaceIcons[value]
            return (
              <Toggle
                key={value}
                active={workplace.includes(value)}
                onClick={() => set({ workplaceType: toggle(workplace, value) })}
                className="min-h-16 flex-col gap-1.5 px-1 [overflow-wrap:anywhere]"
              >
                <Icon aria-hidden="true" className="size-4.5" />
                {t.workplaces[value]}
              </Toggle>
            )
          })}
        </div>
      </Group>

      <Group icon={CalendarDaysIcon} title={t.postedTitle} quiet>
        <div className="grid grid-cols-2 gap-1.5">
          {POSTED_WITHIN.map((days) => (
            <Toggle
              key={days}
              active={search.postedWithinDays === days}
              onClick={() => set({ postedWithinDays: search.postedWithinDays === days ? undefined : days })}
            >
              {t.postedWithin(days)}
            </Toggle>
          ))}
        </div>
      </Group>

      <FilterSelect
        icon={BriefcaseBusinessIcon}
        multiple
        title={t.typeTitle}
        items={EMPLOYMENT_TYPES.map((value) => ({ value, label: t.types[value] }))}
        value={split(search.employmentType)}
        onChange={(v) => set({ employmentType: join(v) })}
      />

      <PayFilter search={search} set={set} homeCountry={fromCountry} />

      <FilterSelect
        icon={ChartNoAxesColumnIncreasingIcon}
        multiple
        title={t.seniorityTitle}
        items={SENIORITIES.map((value) => ({ value, label: t.seniorities[value] }))}
        value={split(search.seniority)}
        onChange={(v) => set({ seniority: join(v) })}
      />

      <FilterSelect
        icon={LayersIcon}
        multiple
        title={t.kindTitle}
        items={CATEGORIES.map((value) => ({ value, label: t.categories[value] }))}
        value={split(search.category)}
        onChange={(v) => set({ category: join(v) })}
      />

      <FilterSelect
        icon={TimerIcon}
        title={t.experienceTitle}
        note={t.experienceNote}
        items={[
          { value: 'any', label: t.experienceAny },
          ...MAX_EXPERIENCE.map((y) => ({ value: String(y), label: t.experienceMax(y) })),
        ]}
        value={String(search.maxExperienceYears ?? 'any')}
        onChange={(v) => set({ maxExperienceYears: v === 'any' ? undefined : Number(v) })}
      />

      <FilterSelect
        searchable
        icon={LanguagesIcon}
        multiple
        title={t.languageTitle}
        items={languageOptions}
        value={split(search.language)}
        onChange={(v) => set({ language: join(v) })}
      />
      <FilterSelect
        searchable
        icon={MessagesSquareIcon}
        multiple
        title={t.speaksTitle}
        note={t.speaksNote}
        items={languageOptions}
        value={split(search.speaks)}
        onChange={(v) => set({ speaks: join(v) })}
      />

      <FilterSelect
        icon={CircleEllipsisIcon}
        multiple
        title={t.moreTitle}
        items={visibleExtra}
        value={visibleExtra.filter(({ value }) => search[value]).map(({ value }) => value)}
        onChange={(values) =>
          set(Object.fromEntries(visibleExtra.map(({ value }) => [value, values.includes(value) || undefined])))
        }
      />

      <LiveInFilter search={search} set={set} homeCountry={homeCountry} />
    </div>
  )
}

/** Keep their country first. Choosing "any" removes the applicant-country filter. */
function LiveInFilter({ search, set, homeCountry }: { search: JobsSearch; set: SetSearch; homeCountry?: string }) {
  const { jobs: t, common } = useT()
  const f = useJobFormat()
  const { locale } = useLocale()
  const first = search.from ?? homeCountry
  const items = useMemo(
    () => [
      { value: 'any', label: common.any },
      ...(first ? [{ value: first, label: f.regionName(first) }] : []),
      ...countryList(locale)
        .filter((c) => c.code !== first)
        .map((c) => ({ value: c.code, label: c.name })),
    ],
    [common.any, locale, first, f],
  )
  return (
    <FilterSelect
      searchable
      icon={Globe2Icon}
      title={t.liveInTitle}
      note={search.from ? t.liveInNote(f.regionName(search.from)) : t.liveInAnyNote}
      value={search.from ?? 'any'}
      items={items}
      onChange={(v) => set({ from: v === 'any' ? undefined : v })}
    />
  )
}

/** Job location: Remote, regions and every country, any of them. */
export function LocationFilter({
  id,
  compact,
  search,
  set,
  className,
}: {
  search: JobsSearch
  set: SetSearch
  className?: string
  id?: string
  compact?: boolean
}) {
  const t = useT().jobs
  const f = useJobFormat()
  const { locale } = useLocale()
  const location = search.location
  const options = useMemo(() => {
    const all: PickOption[] = [
      { value: REMOTE_LOCATION, label: t.locationRemote },
      ...REGIONS.map((r) => ({ value: r as string, label: t.regions[r] })),
      ...countryList(locale).map((c) => ({ value: c.code, label: c.name })),
    ]
    // A picked place the browser doesn't name still shows, by its code.
    const unlisted = split(location)
      .filter((p) => !all.some((o) => o.value === p))
      .map((p) => ({ value: p, label: f.regionName(p) }))
    return [...all, ...unlisted]
  }, [locale, t, f, location])
  return (
    <PickMany
      id={id}
      label={t.locationTitle}
      compact={compact}
      className={className}
      placeholder={t.locationAny}
      options={options}
      value={split(location)}
      onChange={(v) => set({ location: join(v) })}
    />
  )
}

/** `quiet` groups (the buttons that speak for themselves) show no heading, only roomier spacing. */
function Group({
  title,
  icon: Icon,
  quiet,
  children,
}: {
  title: string
  icon: LucideIcon
  quiet?: boolean
  children: ReactNode
}) {
  return (
    <fieldset className={cn('min-w-0 pb-4', quiet && 'pt-4')}>
      <legend className={quiet ? 'sr-only' : 'flex min-h-12 items-center gap-2.5 text-sm font-medium'}>
        <Icon aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
        {title}
      </legend>
      {children}
    </fieldset>
  )
}

type Option = { value: string; label: string }
type FilterSelectProps = {
  title: string
  icon: LucideIcon
  items: Option[]
  note?: string
  searchable?: boolean
} & (
  | { multiple?: false; value: string; onChange: (value: string) => void }
  | { multiple: true; value: string[]; onChange: (value: string[]) => void }
)

/** The whole row opens the menu. Search lives in the popup for long lists. */
function FilterSelect({ title, icon: Icon, items, value, onChange, note, searchable, multiple }: FilterSelectProps) {
  const t = useT().common
  const summaryId = useId()
  const selected = multiple ? value : [value]
  const picked = selected.map((v) => items.find((item) => item.value === v) ?? { value: v, label: v })
  const active = multiple ? value.length > 0 : value !== 'any'
  const trigger = (
    <>
      <Icon aria-hidden="true" className={cn('size-4 shrink-0', active ? 'text-brand' : 'text-muted-foreground')} />
      <span
        className={cn('flex min-w-0 flex-1 flex-wrap items-center justify-between gap-x-1 gap-y-0.5', note && 'pr-7')}
      >
        <span className="text-sm font-medium text-foreground">{title}</span>
        {active && (
          <span id={summaryId} className="max-w-full truncate text-xs font-medium text-brand-strong">
            {picked.map((item) => item.label).join(', ')}
          </span>
        )}
      </span>
    </>
  )
  const button = {
    'aria-label': title,
    'aria-describedby': active ? summaryId : undefined,
    className:
      'flex min-h-11 w-full items-center gap-2.5 rounded-lg border-0 px-0 py-2 text-left whitespace-normal outline-none transition-colors data-placeholder:text-foreground hover:bg-muted hover:text-brand-strong focus-visible:ring-2 focus-visible:ring-ring/50 data-popup-open:text-brand-strong data-[size=default]:h-auto',
    children: trigger,
  }
  const popup = searchable ? (
    <Combobox<Option, boolean>
      multiple={multiple}
      items={items}
      value={multiple ? picked : picked[0]}
      isItemEqualToValue={(a, b) => a.value === b.value}
      onValueChange={(next) => {
        if (Array.isArray(next)) {
          if (multiple) onChange(next.map((item) => item.value))
        } else if (!multiple && next) onChange(next.value)
      }}
    >
      <ComboboxTrigger {...button} />
      <ComboboxContent className="min-w-(--anchor-width)">
        <ComboboxInput aria-label={title} placeholder={t.typeToSearch} showTrigger={false} />
        <ComboboxEmpty>{t.nothingFound}</ComboboxEmpty>
        <ComboboxList>
          {(item: Option) => (
            <ComboboxItem key={item.value} value={item} className="min-h-9 cursor-pointer">
              {item.label}
            </ComboboxItem>
          )}
        </ComboboxList>
      </ComboboxContent>
    </Combobox>
  ) : (
    <Select<string, boolean>
      multiple={multiple}
      value={value}
      items={items}
      onValueChange={(next) => {
        if (Array.isArray(next)) {
          if (multiple) onChange(next)
        } else if (!multiple && next !== null) onChange(next)
      }}
    >
      <SelectTrigger {...button} />
      <SelectContent alignItemWithTrigger={false} className="p-1">
        {items.map((item) => (
          <SelectItem
            key={item.value}
            value={item.value}
            className="min-h-9 [&>span:first-child]:min-w-0 [&>span:first-child]:shrink [&>span:first-child]:whitespace-normal"
          >
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
  return (
    <div className="relative flex items-center">
      {popup}
      {note && <FilterHelp title={title} note={note} />}
    </div>
  )
}

function FilterHelp({ title, note }: { title: string; note: string }) {
  const t = useT().jobs
  return (
    <Popover.Root>
      <Popover.Trigger
        aria-label={t.filterHelp(title)}
        openOnHover
        className="absolute right-5 grid size-8 place-items-center rounded-full text-muted-foreground outline-none hover:bg-muted hover:text-brand-strong focus-visible:ring-2 focus-visible:ring-ring/50 data-popup-open:text-brand"
      >
        <InfoIcon className="size-4" aria-hidden="true" />
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner side="top" sideOffset={6} collisionPadding={12} className="z-50">
          <Popover.Popup
            aria-label={title}
            className="w-64 max-w-[calc(100vw-2rem)] rounded-xl border bg-popover px-3.5 py-3 text-sm leading-relaxed text-popover-foreground shadow-card outline-none"
          >
            {note}
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  )
}

const workplaceIcons = { REMOTE: HouseIcon, HYBRID: PanelsTopLeftIcon, ONSITE: Building2Icon }

function toggle(values: string[], value: string) {
  return join(values.includes(value) ? values.filter((item) => item !== value) : [...values, value])
}

export function Toggle({
  active,
  onClick,
  className,
  children,
}: {
  active: boolean
  onClick: () => void
  className?: string
  children: ReactNode
}) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={cn(
        'inline-flex min-h-8 items-center justify-center rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring/50',
        active
          ? 'border-brand/50 bg-brand-soft text-brand-strong hover:bg-brand/15'
          : 'border-transparent bg-muted text-foreground/80 hover:border-brand/35 hover:bg-brand-wash',
        className,
      )}
    >
      {children}
    </button>
  )
}

/** One choice from a short list. */
function Choose({
  label,
  value,
  items,
  onChange,
  className,
}: {
  label: string
  value: string
  items: Option[]
  onChange: (value: string) => void
  className?: string
}) {
  return (
    <Select items={items} value={value} onValueChange={(v) => v !== null && onChange(String(v))}>
      <SelectTrigger aria-label={label} className={cn('w-full', className)}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {items.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

// ── Pay ─────────────────────────────────────────────────────────────────────

/**
 * A typed amount as a whole number, or null when it can't be read. Symbols, spaces and group
 * separators are ignored; a k or m after the number multiplies it ("50k", "1.5m").
 */
function readAmount(text: string): number | null {
  const match = /^(\d+(?:[.,]\d+)?)(k|m)?$/.exec(
    text
      .toLowerCase()
      .replace(/[^\dkm.,]/g, '')
      .replace(/[.,](?=\d{3}(\D|$))/g, ''),
  )
  if (!match) return null
  const amount = Math.floor(Number(match[1]!.replace(',', '.')) * (match[2] === 'k' ? 1e3 : match[2] === 'm' ? 1e6 : 1))
  return amount > 0 ? Math.min(amount, 100_000_000) : null
}

/** Pay: any, only jobs that show pay, or at least an amount in a currency an hour / a month / a year. */
function PayFilter({ search, set, homeCountry }: { search: JobsSearch; set: SetSearch; homeCountry?: string }) {
  const t = useT().jobs
  const mode = search.minPay ? 'min' : search.hasPay ? 'stated' : 'any'
  const [draft, setDraft] = useState<string | null>(null)
  const home = currencyOfCountry(homeCountry)
  const currency = search.payCurrency ?? 'USD'
  const currencies = [...new Set([...(home ? [home] : []), ...COMMON_CURRENCIES, currency])]
  const unit = search.payUnit ?? 'MONTH'

  const commit = () => {
    if (draft === null) return
    const amount = readAmount(draft)
    setDraft(null)
    if (amount !== null && amount !== search.minPay) set({ minPay: amount })
  }

  return (
    <div>
      <FilterSelect
        icon={BanknoteIcon}
        title={t.payTitle}
        note={mode === 'min' ? t.payNote : undefined}
        value={mode}
        items={[
          { value: 'any', label: t.payAny },
          { value: 'stated', label: t.payStated },
          { value: 'min', label: t.payMin },
        ]}
        onChange={(m) =>
          set(
            m === 'min'
              ? {
                  hasPay: undefined,
                  minPay: search.minPay ?? PAY_START.MONTH,
                  payUnit: unit,
                  payCurrency: search.payCurrency ?? home ?? 'USD',
                }
              : { hasPay: m === 'stated' || undefined, minPay: undefined, payUnit: undefined, payCurrency: undefined },
          )
        }
      />
      {mode === 'min' && (
        <div className="space-y-2 pb-4">
          <div className="flex gap-2">
            <Input
              inputMode="numeric"
              aria-label={t.payAmount}
              className="min-w-0 flex-1 tabular-nums"
              value={draft ?? String(search.minPay)}
              onChange={(e) => setDraft(e.target.value)}
              onBlur={commit}
              onKeyDown={(e) => e.key === 'Enter' && commit()}
            />
            <Choose
              label={t.payCurrency}
              className="w-24"
              value={currency}
              items={currencies.map((c) => ({ value: c, label: c }))}
              onChange={(c) => set({ payCurrency: c })}
            />
          </div>
          <Choose
            label={t.payUnit}
            value={unit}
            items={PAY_UNITS.map((u) => ({ value: u, label: t.payUnits[u] }))}
            onChange={(u) => set({ payUnit: u as PayUnit, minPay: PAY_START[u as PayUnit] })}
          />
        </div>
      )}
    </div>
  )
}

// ── Chips for the filters that are on ───────────────────────────────────────

type Chip = { key: string; label: string; clear: Partial<JobsSearch> }

/**
 * Every filter that is on, as a chip with what removing it changes. employerName names the employer
 * search.employer is (the page's employer prop).
 */
export function activeChips(search: JobsSearch, t: T, f: JobFormat, employerName?: string): Chip[] {
  const chips: Chip[] = []
  if (search.employer)
    chips.push({ key: 'employer', label: t.atCompany(employerName ?? '…'), clear: { employer: undefined } })
  const each = <K extends keyof JobsSearch>(key: K, label: (v: string) => string) => {
    const values = split(search[key] as string | undefined)
    for (const v of values)
      chips.push({ key: `${key}:${v}`, label: label(v), clear: { [key]: join(values.filter((x) => x !== v)) } })
  }
  if (search.from) chips.push({ key: 'from', label: t.liveIn(f.regionName(search.from)), clear: { from: undefined } })
  each('location', (v) => (v === REMOTE_LOCATION ? t.remoteJobsChip : t.jobIn(f.applicantPlace(v))))
  each('workplaceType', (v) => t.workplaces[v as keyof T['workplaces']])
  each('category', (v) => t.categories[v as keyof T['categories']])
  each('seniority', (v) => t.seniorities[v as keyof T['seniorities']])
  if (search.minPay && search.payUnit && search.payCurrency)
    chips.push({
      key: 'pay',
      label: t.payChip(f.money(search.minPay, search.payCurrency), search.payUnit),
      clear: { minPay: undefined, payUnit: undefined, payCurrency: undefined },
    })
  if (search.hasPay) chips.push({ key: 'hasPay', label: t.payStated, clear: { hasPay: undefined } })
  if (search.postedWithinDays)
    chips.push({
      key: 'posted',
      label: t.postedWithin(search.postedWithinDays),
      clear: { postedWithinDays: undefined },
    })
  each('employmentType', (v) => t.types[v as keyof T['types']])
  if (search.maxExperienceYears !== undefined)
    chips.push({
      key: 'exp',
      label: t.experienceMax(search.maxExperienceYears),
      clear: { maxExperienceYears: undefined },
    })
  each('speaks', (v) => t.speaksChip(f.languageName(v)))
  each('language', f.languageName)
  if (search.visa) chips.push({ key: 'visa', label: t.visaChip, clear: { visa: undefined } })
  if (search.hideAgencies)
    chips.push({ key: 'agencies', label: t.hideAgenciesChip, clear: { hideAgencies: undefined } })
  if (search.marketplaces)
    chips.push({ key: 'marketplaces', label: t.includeMarketplacesChip, clear: { marketplaces: undefined } })
  if (search.hideDuplicates)
    chips.push({ key: 'dupes', label: t.hideDuplicatesChip, clear: { hideDuplicates: undefined } })
  return chips
}

export function ActiveFilters({ chips, set, onReset }: { chips: Chip[]; set: SetSearch; onReset: () => void }) {
  const t = useT().jobs
  if (!chips.length) return null
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {chips.map((c) => (
        <span
          key={c.key}
          className="inline-flex min-h-7 items-center gap-1 rounded-full border border-brand/10 bg-brand-wash pr-0.5 pl-2.5 text-xs font-medium text-brand-strong"
        >
          {c.label}
          <button
            type="button"
            aria-label={t.removeFilter(c.label)}
            onClick={() => set(c.clear)}
            className="grid size-6 shrink-0 place-items-center rounded-full text-brand-strong/75 transition-colors outline-none hover:bg-brand-soft hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50"
          >
            <XIcon className="size-3.5" />
          </button>
        </span>
      ))}
      <Button variant="link" size="sm" className="text-muted-foreground" onClick={onReset}>
        {t.reset}
      </Button>
    </div>
  )
}
