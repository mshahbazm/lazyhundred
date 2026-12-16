/**
 * Work experience and education: a list of entries on the page, each opened in a dialog to edit.
 * "Done" puts the entry into the draft; the page's Save saves it.
 */
import type { ContractType, EducationEntry, WorkEntry } from '@/types/profile'
import { ChevronDownIcon } from 'lucide-react'
import { useMemo, useState, type ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { useLocale, useT } from '@/i18n'
import { EditButton, ProfileRow, ProfileSection } from './display'
import { ProfileLink } from './profile-header'
import { CheckRow, ChoiceSelect, Field, LineList, SelectField, TagInput, TextAreaField, TextField } from './fields'
import { CONTRACT_TYPES, opt } from './sections'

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
  return (w: Partial<WorkEntry>) => {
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

function Entry({
  period,
  title,
  label,
  meta,
  edit,
  children,
}: {
  period: string
  title: ReactNode
  label: string
  meta: string
  edit: () => void
  children?: ReactNode
}) {
  return (
    <li>
      <ProfileRow label={period}>
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <h3 className="font-medium leading-6">{title}</h3>
            {meta && <p className="mt-0.5 text-[0.9375rem] text-muted-foreground">{meta}</p>}
          </div>
          <div className="-mt-1">
            <EditButton label={label} edit={edit} />
          </div>
        </div>
        {children}
      </ProfileRow>
    </li>
  )
}

function RoleDetails({ entry }: { entry: WorkEntry }) {
  const t = useT().profile
  const [expanded, setExpanded] = useState(false)
  const bullets = entry.highlights?.filter(Boolean) ?? []
  const extra = bullets.length > 2
  return (
    <>
      {bullets.length > 0 && (
        <ul className="mt-2 list-disc space-y-1 pl-4 text-sm leading-relaxed text-muted-foreground marker:text-muted-foreground/60">
          {(expanded ? bullets : bullets.slice(0, 2)).map((b, i) => (
            <li key={i}>{b}</li>
          ))}
        </ul>
      )}
      {entry.skills?.length > 0 && (!extra || expanded) && (
        <p className="mt-2 text-sm text-muted-foreground">{entry.skills.join(' · ')}</p>
      )}
      {extra && (
        <button
          type="button"
          className="mt-2 inline-flex items-center gap-1 rounded text-sm font-medium text-muted-foreground hover:text-foreground focus-ring"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
        >
          {expanded ? t.hideDetails : t.showDetails}
          <ChevronDownIcon className={expanded ? 'size-3.5 rotate-180' : 'size-3.5'} />
        </button>
      )}
    </>
  )
}

// ── Work ──

/** Current jobs first, then by when they ended, then by when they started (undated ones keep their place last). */
export function newestFirst(work: WorkEntry[]): WorkEntry[] {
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

export function WorkSection({ work, edit }: { work: WorkEntry[]; edit: (entry?: WorkEntry) => void }) {
  const t = useT().profile
  const period = usePeriod()
  return (
    <ProfileSection title={t.workTitle} edit={() => edit()} add={t.addRole}>
      {work.length === 0 && (
        <button
          type="button"
          className="rounded text-left text-muted-foreground hover:text-foreground focus-ring"
          onClick={() => edit()}
        >
          {t.workDescription}
        </button>
      )}
      <ul className="mt-5 space-y-8 empty:hidden">
        {newestFirst(work).map((w) => (
          <Entry
            key={w.id}
            period={period(w)}
            title={
              <>
                {w.title}
                {w.title && w.company && ` ${t.roleAt} `}
                {w.companyUrl && w.company ? <ProfileLink value={w.companyUrl}>{w.company}</ProfileLink> : w.company}
                {!w.title && !w.company && t.untitledRole}
              </>
            }
            label={[w.title, w.company].filter(Boolean).join(' · ') || t.untitledRole}
            meta={[w.location, w.contractType && t.contract[w.contractType]].filter(Boolean).join(' · ')}
            edit={() => edit(w)}
          >
            <RoleDetails entry={w} />
          </Entry>
        ))}
      </ul>
    </ProfileSection>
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

export function WorkForm({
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
      className="grid min-w-0 grid-cols-1 gap-5"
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
      <DialogFooter className="sticky -bottom-4 z-10 flex-row justify-between bg-popover sm:justify-between">
        {isNew ? (
          <span />
        ) : (
          <Button type="button" variant="destructive" onClick={onRemove}>
            {t.remove}
          </Button>
        )}
        <Button type="submit" disabled={!entry.title.trim() && !entry.company.trim()}>
          {t.done}
        </Button>
      </DialogFooter>
    </form>
  )
}

// ── Education ──

export function EducationSection({
  education,
  edit,
}: {
  education: EducationEntry[]
  edit: (entry?: EducationEntry) => void
}) {
  const t = useT().profile
  const period = usePeriod()
  return (
    <ProfileSection title={t.educationTitle} edit={() => edit()} add={t.addEducation}>
      <ul className="mt-5 space-y-7">
        {education.map((e) => (
          <Entry
            key={e.id}
            title={e.school || e.degree || t.newEducation}
            label={e.school || e.degree || t.newEducation}
            meta={[[e.school && e.degree, e.fieldOfStudy].filter(Boolean).join(', '), e.gpa && `${t.gpa} · ${e.gpa}`]
              .filter(Boolean)
              .join(' · ')}
            period={period(e)}
            edit={() => edit(e)}
          >
            {e.description && (
              <p className="mt-2 text-sm leading-relaxed whitespace-pre-line text-muted-foreground">{e.description}</p>
            )}
          </Entry>
        ))}
      </ul>
    </ProfileSection>
  )
}

export function EducationForm({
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
      className="grid min-w-0 grid-cols-1 gap-5"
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
      <DialogFooter className="sticky -bottom-4 z-10 flex-row justify-between bg-popover sm:justify-between">
        {isNew ? (
          <span />
        ) : (
          <Button type="button" variant="destructive" onClick={onRemove}>
            {t.remove}
          </Button>
        )}
        <Button type="submit" disabled={!entry.school.trim() && !entry.degree.trim()}>
          {t.done}
        </Button>
      </DialogFooter>
    </form>
  )
}
