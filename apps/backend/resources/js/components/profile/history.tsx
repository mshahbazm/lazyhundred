/**
 * Work experience and education: a list of entries on the page, each opened in a dialog to edit.
 * "Done" puts the entry into the draft; the page's Save saves it.
 */
import { uid, type ContractType, type EducationEntry, type WorkEntry } from '@/types/profile'
import { BriefcaseIcon, GraduationCapIcon, PencilIcon, PlusIcon } from 'lucide-react'
import { useMemo, useState, type ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { useLocale, useT } from '@/i18n'
import { cn } from '@/lib/cn'
import { CheckRow, ChoiceSelect, Field, LineList, SelectField, TagInput, TextAreaField, TextField } from './fields'
import { CONTRACT_TYPES, ProfileCard, opt, type SectionProps } from './sections'

function useMonthNames() {
  const { locale } = useLocale()
  return useMemo(() => {
    const format = new Intl.DateTimeFormat(locale, { month: 'short', timeZone: 'UTC' })
    return Array.from({ length: 12 }, (_, i) => format.format(new Date(Date.UTC(2020, i, 1))))
  }, [locale])
}

/** "Mar 2021 – Now", in the reader's language. */
function usePeriod() {
  const months = useMonthNames()
  const t = useT().profile
  const ym = (year?: number, month?: number) => (year ? (month ? `${months[month - 1]} ${year}` : String(year)) : '')
  return (w: Pick<WorkEntry, 'startYear' | 'startMonth' | 'endYear' | 'endMonth' | 'isCurrent'>) => {
    const start = ym(w.startYear, w.startMonth)
    const end = w.isCurrent ? t.present : ym(w.endYear, w.endMonth)
    return [start, end].filter(Boolean).join(' – ')
  }
}

/** A month (optional) and a year. */
function MonthYear({
  label,
  month,
  year,
  onChange,
}: {
  label: string
  month?: number
  year?: number
  onChange: (month: number | undefined, year: number | undefined) => void
}) {
  const t = useT().profile
  const months = useMonthNames()
  return (
    <Field label={label}>
      {(id) => (
        <div className="grid grid-cols-[1fr_6rem] gap-2">
          <ChoiceSelect
            id={id}
            ariaLabel={`${label}: ${t.month}`}
            value={month ? String(month) : ''}
            choices={months.map((name, i) => ({ value: String(i + 1), label: name }))}
            placeholder={t.month}
            onChange={(v) => onChange(v ? Number(v) : undefined, year)}
          />
          <Input
            aria-label={`${label}: ${t.year}`}
            type="number"
            inputMode="numeric"
            min={1950}
            max={2100}
            placeholder={t.year}
            value={year ?? ''}
            onChange={(e) => onChange(month, Number(e.target.value) || undefined)}
          />
        </div>
      )}
    </Field>
  )
}

/**
 * One entry of a history, LinkedIn-style: a mark on a vertical line, then the title, who and where and when,
 * what the person did there (the bullets) and the tools. Everything saved shows here, so the page is the CV
 * as it will be read. `nudge` asks for the bullets when there are none.
 */
function Entry({
  icon,
  title,
  sub,
  meta,
  current,
  bullets = [],
  note,
  chips = [],
  nudge,
  onClick,
  editLabel,
}: {
  icon: ReactNode
  title: string
  sub?: string
  meta?: string
  current?: boolean
  bullets?: string[]
  note?: string
  chips?: string[]
  nudge?: string
  onClick: () => void
  editLabel: string
}) {
  return (
    <li className="group/entry flex gap-4">
      <div className="flex shrink-0 flex-col items-center">
        <span
          className={cn(
            'grid size-11 place-items-center rounded-xl border [&_svg]:size-5',
            current ? 'border-transparent bg-brand-soft text-brand-strong' : 'bg-card text-muted-foreground',
          )}
        >
          {icon}
        </span>
        <span className="mt-2 w-px flex-1 bg-border group-last/entry:hidden" aria-hidden="true" />
      </div>
      <div className="min-w-0 flex-1 pb-8 group-last/entry:pb-0">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <h3 className="font-semibold leading-snug">{title}</h3>
            {sub && <p className="text-sm">{sub}</p>}
            {meta && <p className="text-sm text-muted-foreground">{meta}</p>}
          </div>
          <Button type="button" variant="ghost" size="sm" aria-label={`${editLabel}: ${title}`} onClick={onClick}>
            <PencilIcon />
            {editLabel}
          </Button>
        </div>
        {note && <p className="mt-2 max-w-3xl text-sm leading-relaxed whitespace-pre-line">{note}</p>}
        {bullets.length > 0 && (
          <ul className="mt-2 max-w-3xl list-disc space-y-1 pl-5 text-sm leading-relaxed marker:text-muted-foreground">
            {bullets.map((b, i) => (
              <li key={i}>{b}</li>
            ))}
          </ul>
        )}
        {bullets.length === 0 && nudge && (
          <button
            type="button"
            onClick={onClick}
            className="mt-2 text-sm font-medium text-brand-strong underline-offset-4 outline-none hover:underline focus-visible:underline"
          >
            + {nudge}
          </button>
        )}
        {chips.length > 0 && (
          <ul className="mt-3 flex flex-wrap gap-1.5">
            {chips.map((c) => (
              <li key={c} className="rounded-full bg-muted px-2.5 py-0.5 text-xs text-muted-foreground">
                {c}
              </li>
            ))}
          </ul>
        )}
      </div>
    </li>
  )
}

function HistoryList({ empty, children }: { empty: boolean; children: ReactNode }) {
  const t = useT().profile
  if (empty) return <p className="text-sm text-muted-foreground">{t.none}</p>
  return <ul>{children}</ul>
}

// ── Work ──

/** Current jobs first, then by when they ended, then by when they started (undated ones keep their place last). */
function newestFirst(work: WorkEntry[]): WorkEntry[] {
  const month = (year?: number, m?: number) => (year ? year * 12 + (m ?? 12) : 0)
  const key = (w: WorkEntry) => [
    w.isCurrent ? 1 : 0,
    w.isCurrent ? 0 : month(w.endYear, w.endMonth),
    month(w.startYear, w.startMonth),
  ]
  return [...work].sort((a, b) => {
    const [x, y] = [key(a), key(b)]
    return y[0]! - x[0]! || y[1]! - x[1]! || y[2]! - x[2]!
  })
}

export function WorkSection({ p, update }: SectionProps) {
  const t = useT().profile
  const period = usePeriod()
  /** The entry open in the dialog: a copy, put back on Done. `isNew` adds it on Done instead. */
  const [open, setOpen] = useState<{ entry: WorkEntry; isNew: boolean } | null>(null)
  const commit = (entry: WorkEntry, isNew: boolean) =>
    update((d) => ({
      ...d,
      work: newestFirst(isNew ? [entry, ...d.work] : d.work.map((w) => (w.id === entry.id ? entry : w))),
    }))
  return (
    <ProfileCard id="work" title={t.workTitle} description={t.workDescription}>
      <div className="grid gap-5">
        <HistoryList empty={p.work.length === 0}>
          {p.work.map((w) => (
            <Entry
              key={w.id}
              icon={<BriefcaseIcon />}
              title={w.title || t.untitledRole}
              sub={[w.company, w.contractType && t.contract[w.contractType]].filter(Boolean).join(' · ')}
              meta={[period(w), w.location].filter(Boolean).join(' · ')}
              current={w.isCurrent}
              bullets={w.highlights}
              chips={w.skills}
              nudge={t.addRoleDetails}
              editLabel={t.edit}
              onClick={() => setOpen({ entry: w, isNew: false })}
            />
          ))}
        </HistoryList>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="justify-self-start"
          onClick={() =>
            setOpen({
              entry: { id: uid(), company: '', title: '', isCurrent: false, skills: [], highlights: [] },
              isNew: true,
            })
          }
        >
          <PlusIcon />
          {t.addRole}
        </Button>
      </div>
      <Dialog open={open !== null} onOpenChange={(next) => !next && setOpen(null)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-2xl">
          {open && (
            <WorkForm
              key={open.entry.id}
              initial={open.entry}
              isNew={open.isNew}
              onDone={(entry) => {
                commit(entry, open.isNew)
                setOpen(null)
              }}
              onRemove={() => {
                update((d) => ({ ...d, work: d.work.filter((w) => w.id !== open.entry.id) }))
                setOpen(null)
              }}
            />
          )}
        </DialogContent>
      </Dialog>
    </ProfileCard>
  )
}

/** Just the essentials of one job: the first-run step uses these too. */
export function WorkBasics({
  entry,
  onChange,
  autoFocus,
}: {
  entry: WorkEntry
  onChange: (entry: WorkEntry) => void
  autoFocus?: boolean
}) {
  const t = useT().profile
  return (
    <div className="grid gap-4">
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          label={t.roleTitle}
          autoFocus={autoFocus}
          value={entry.title}
          onChange={(title) => onChange({ ...entry, title })}
        />
        <TextField label={t.company} value={entry.company} onChange={(company) => onChange({ ...entry, company })} />
        <MonthYear
          label={t.started}
          month={entry.startMonth}
          year={entry.startYear}
          onChange={(startMonth, startYear) => onChange({ ...entry, startMonth, startYear })}
        />
        {!entry.isCurrent && (
          <MonthYear
            label={t.ended}
            month={entry.endMonth}
            year={entry.endYear}
            onChange={(endMonth, endYear) => onChange({ ...entry, endMonth, endYear })}
          />
        )}
      </div>
      <div className="sm:max-w-64">
        <CheckRow
          checked={entry.isCurrent}
          onChange={(isCurrent) =>
            onChange({ ...entry, isCurrent, ...(isCurrent && { endMonth: undefined, endYear: undefined }) })
          }
        >
          {t.current}
        </CheckRow>
      </div>
    </div>
  )
}

function WorkForm({
  initial,
  isNew,
  onDone,
  onRemove,
}: {
  initial: WorkEntry
  isNew: boolean
  onDone: (entry: WorkEntry) => void
  onRemove: () => void
}) {
  const t = useT().profile
  const [entry, setEntry] = useState(initial)
  return (
    <form
      className="grid gap-5"
      onSubmit={(e) => {
        e.preventDefault()
        onDone({ ...entry, highlights: entry.highlights.filter((h) => h.trim()) })
      }}
    >
      <DialogHeader>
        <DialogTitle>{isNew ? t.newRole : t.editRole}</DialogTitle>
      </DialogHeader>
      <WorkBasics entry={entry} onChange={setEntry} autoFocus={isNew} />
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          label={t.workLocation}
          value={entry.location}
          onChange={(v) => setEntry({ ...entry, location: opt(v) })}
        />
        <SelectField
          label={t.contractType}
          value={entry.contractType ?? ''}
          placeholder={t.pickOne}
          choices={CONTRACT_TYPES.map((key) => ({ value: key, label: t.contract[key] }))}
          onChange={(v) => setEntry({ ...entry, contractType: (v || undefined) as ContractType | undefined })}
        />
        <TextField
          label={t.companyUrl}
          type="url"
          placeholder="https://"
          className="sm:col-span-2"
          value={entry.companyUrl}
          onChange={(v) => setEntry({ ...entry, companyUrl: opt(v) })}
        />
      </div>
      <Field label={t.roleSkills}>
        {(id) => (
          <TagInput
            id={id}
            items={entry.skills}
            placeholder={t.skillPlaceholder}
            removeLabel={t.removeTag}
            onChange={(skills) => setEntry({ ...entry, skills })}
          />
        )}
      </Field>
      <Field label={t.roleHighlights}>
        {() => (
          <LineList
            multiline
            items={entry.highlights}
            placeholder={t.roleHighlightPlaceholder}
            addLabel={t.addHighlight}
            removeLabel={t.remove}
            onChange={(highlights) => setEntry({ ...entry, highlights })}
          />
        )}
      </Field>
      <DialogFooter className="sm:justify-between">
        {isNew ? (
          <span />
        ) : (
          <Button type="button" variant="destructive" onClick={onRemove}>
            {t.remove}
          </Button>
        )}
        <Button type="submit">{t.done}</Button>
      </DialogFooter>
    </form>
  )
}

// ── Education ──

export function EducationSection({ p, update }: SectionProps) {
  const t = useT().profile
  const [open, setOpen] = useState<{ entry: EducationEntry; isNew: boolean } | null>(null)
  return (
    <ProfileCard
      id="education"
      title={t.educationTitle}
      description={t.educationDescription}
      fold={{ filled: p.education.length > 0 }}
    >
      <div className="grid gap-5">
        <HistoryList empty={p.education.length === 0}>
          {p.education.map((e) => (
            <Entry
              key={e.id}
              icon={<GraduationCapIcon />}
              title={e.school || t.newEducation}
              sub={[e.degree, e.fieldOfStudy].filter(Boolean).join(', ')}
              meta={[[e.startYear, e.isCurrent ? t.present : e.endYear].filter(Boolean).join(' – '), e.gpa]
                .filter(Boolean)
                .join(' · ')}
              note={e.description}
              current={e.isCurrent}
              editLabel={t.edit}
              onClick={() => setOpen({ entry: e, isNew: false })}
            />
          ))}
        </HistoryList>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="justify-self-start"
          onClick={() => setOpen({ entry: { id: uid(), school: '', degree: '' }, isNew: true })}
        >
          <PlusIcon />
          {t.addEducation}
        </Button>
      </div>
      <Dialog open={open !== null} onOpenChange={(next) => !next && setOpen(null)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-xl">
          {open && (
            <EducationForm
              key={open.entry.id}
              initial={open.entry}
              isNew={open.isNew}
              onDone={(entry) => {
                update((d) => ({
                  ...d,
                  education: open.isNew
                    ? [...d.education, entry]
                    : d.education.map((x) => (x.id === entry.id ? entry : x)),
                }))
                setOpen(null)
              }}
              onRemove={() => {
                update((d) => ({ ...d, education: d.education.filter((x) => x.id !== open.entry.id) }))
                setOpen(null)
              }}
            />
          )}
        </DialogContent>
      </Dialog>
    </ProfileCard>
  )
}

function EducationForm({
  initial,
  isNew,
  onDone,
  onRemove,
}: {
  initial: EducationEntry
  isNew: boolean
  onDone: (entry: EducationEntry) => void
  onRemove: () => void
}) {
  const t = useT().profile
  const [entry, setEntry] = useState(initial)
  const year = (label: string, value: number | undefined, set: (v: number | undefined) => void) => (
    <Field label={label}>
      {(id) => (
        <Input
          id={id}
          type="number"
          inputMode="numeric"
          min={1950}
          max={2100}
          value={value ?? ''}
          onChange={(e) => set(Number(e.target.value) || undefined)}
        />
      )}
    </Field>
  )
  return (
    <form
      className="grid gap-5"
      onSubmit={(e) => {
        e.preventDefault()
        onDone(entry)
      }}
    >
      <DialogHeader>
        <DialogTitle>{isNew ? t.newEducation : t.editEducation}</DialogTitle>
      </DialogHeader>
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          label={t.school}
          className="sm:col-span-2"
          autoFocus={isNew}
          value={entry.school}
          onChange={(school) => setEntry({ ...entry, school })}
        />
        <TextField label={t.degree} value={entry.degree} onChange={(degree) => setEntry({ ...entry, degree })} />
        <TextField
          label={t.fieldOfStudy}
          value={entry.fieldOfStudy}
          onChange={(v) => setEntry({ ...entry, fieldOfStudy: opt(v) })}
        />
        {year(t.fromYear, entry.startYear, (startYear) => setEntry({ ...entry, startYear }))}
        {!entry.isCurrent && year(t.toYear, entry.endYear, (endYear) => setEntry({ ...entry, endYear }))}
      </div>
      <div className="sm:max-w-64">
        <CheckRow
          checked={Boolean(entry.isCurrent)}
          onChange={(isCurrent) =>
            setEntry({ ...entry, isCurrent: isCurrent || undefined, ...(isCurrent && { endYear: undefined }) })
          }
        >
          {t.studyingNow}
        </CheckRow>
      </div>
      <TextField
        label={t.gpa}
        className="sm:max-w-48"
        value={entry.gpa}
        onChange={(v) => setEntry({ ...entry, gpa: opt(v) })}
      />
      <TextAreaField
        label={t.educationNotes}
        rows={3}
        value={entry.description}
        onChange={(v) => setEntry({ ...entry, description: opt(v) })}
      />
      <DialogFooter className="sm:justify-between">
        {isNew ? (
          <span />
        ) : (
          <Button type="button" variant="destructive" onClick={onRemove}>
            {t.remove}
          </Button>
        )}
        <Button type="submit">{t.done}</Button>
      </DialogFooter>
    </form>
  )
}
