// The CV editor: the CV as blocks on one side, the real PDF on the other,
// redrawn as you type. The same component in the dashboard and in the
// extension's panel; each host saves what it hands back (the profile when its
// facts changed, then the content with a freshly drawn PDF). Wide, the two
// sides sit next to each other; in the ~400px panel, Edit and Preview are tabs.

import type { Profile } from '@lazyhundred/shared/profile'
import { ArrowDown, ArrowUp, Eye, EyeOff, Info, LoaderCircle, Mail, MapPin, Phone } from 'lucide-react'
import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react'
import * as D from './draft'
import { AddButton, BlockAction, Chips, Field, Lines, MonthYear, Text, cx } from './fields'
import { type EditorText, editorText } from './text'

export type CvEditorProps = {
  /** The saved profile. */
  profile: Profile
  /** The CV's saved content. */
  content: D.CvContent
  templateId?: string | null
  /** The host's language ('en', 'de', …). */
  locale: string
  /** Saves the draft: `profile` is null when none of its facts changed. Rejects to say it failed. */
  onSave: (saved: { profile: Profile | null; content: D.CvContent }) => Promise<void>
  /** Left of the toolbar: a way back, the CV's name. */
  title?: ReactNode
  /** Right of the toolbar, before Save: e.g. a way to change the design. */
  actions?: ReactNode
  /** Under the blocks: e.g. a link to the profile. */
  footer?: ReactNode
  onDirtyChange?: (dirty: boolean) => void
}

export function CvEditor({ profile, content, templateId, locale, onSave, title, actions, footer, onDirtyChange }: CvEditorProps) {
  const t = editorText(locale)
  const [base, setBase] = useState(() => ({ profile, content }))
  const [draft, setDraft] = useState(() => D.startDraft(profile, content))
  const [view, setView] = useState<'edit' | 'preview'>('edit')
  const [saving, setSaving] = useState(false)
  const [failed, setFailed] = useState(false)
  const [justSaved, setJustSaved] = useState(false)
  const [focusId, setFocusId] = useState<string | null>(null)

  const finished = useMemo(() => D.finish(draft, base.profile), [draft, base.profile])
  const dirty = finished.profileChanged || JSON.stringify(finished.content) !== JSON.stringify(base.content)
  const preview = usePreview(finished.profile, finished.content, templateId)

  useEffect(() => onDirtyChange?.(dirty), [dirty, onDirtyChange])
  useEffect(() => {
    if (!dirty) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  const save = async () => {
    if (saving || !dirty) return
    setSaving(true)
    setFailed(false)
    const done = finished
    try {
      await onSave({ profile: done.profileChanged ? done.profile : null, content: done.content })
      setBase({ profile: done.profile, content: done.content })
      setDraft((d) => ({ ...d, profile: done.profile, content: done.content }))
      setJustSaved(true)
    } catch {
      setFailed(true)
    } finally {
      setSaving(false)
    }
  }
  useEffect(() => {
    if (!justSaved) return
    const timer = setTimeout(() => setJustSaved(false), 2500)
    return () => clearTimeout(timer)
  }, [justSaved])
  const change = (fn: (d: D.Draft) => D.Draft) => {
    setJustSaved(false)
    setDraft(fn)
  }

  const status = saving ? t.saving : failed ? t.saveFailed : dirty ? t.unsaved : justSaved ? t.saved : ''

  return (
    <div
      className="@container flex min-h-0 flex-col text-(--foreground)"
      onKeyDown={(e) => {
        if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
          e.preventDefault()
          void save()
        }
      }}
    >
      <div className="sticky top-0 z-10 flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-(--border) bg-(--background)/95 px-1 pt-1 pb-3 backdrop-blur">
        <div className="min-w-0 flex-1">{title}</div>
        <div className="flex items-center gap-2">
          {status && (
            <span
              role="status"
              className={cx('text-[12.5px] whitespace-nowrap', failed ? 'text-(--destructive)' : 'text-(--muted-foreground)')}
            >
              {status}
            </span>
          )}
          {actions}
          <button
            type="button"
            onClick={() => void save()}
            disabled={!dirty || saving}
            className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-lg bg-(--primary) px-3.5 text-sm font-medium text-(--primary-foreground) transition-opacity disabled:cursor-default disabled:opacity-40"
          >
            {saving && <LoaderCircle size={15} className="animate-spin" />}
            {t.save}
          </button>
        </div>
        <div
          role="tablist"
          className="flex w-full rounded-lg bg-(--muted) p-0.5 @min-[860px]:hidden"
        >
          {(['edit', 'preview'] as const).map((v) => (
            <button
              key={v}
              type="button"
              role="tab"
              aria-selected={view === v}
              onClick={() => setView(v)}
              className={cx(
                'h-8 flex-1 cursor-pointer rounded-md text-[13px] font-medium',
                view === v ? 'bg-(--background) text-(--foreground) shadow-sm' : 'text-(--muted-foreground)',
              )}
            >
              {v === 'edit' ? t.edit : t.preview}
            </button>
          ))}
        </div>
      </div>

      <div className="grid min-h-0 gap-6 pt-4 @min-[860px]:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <div className={cx('grid content-start gap-4', view !== 'edit' && 'hidden @min-[860px]:grid')}>
          <p className="m-0 flex gap-2 rounded-lg bg-(--brand-wash) px-3 py-2.5 text-[12.5px] leading-snug text-(--muted-foreground)">
            <Info size={15} className="mt-px shrink-0 text-(--brand)" />
            {t.sharedNote}
          </p>
          <Blocks draft={draft} change={change} t={t} locale={locale} focusId={focusId} setFocusId={setFocusId} />
          <p className="m-0 px-1 text-[12.5px] text-(--muted-foreground)">
            {t.fromProfile} {footer}
          </p>
        </div>
        <div className={cx(view !== 'preview' && 'hidden @min-[860px]:block')}>
          <Preview {...preview} t={t} />
        </div>
      </div>
    </div>
  )
}

/** The PDF as it will be sent, redrawn a moment after you stop typing. */
function usePreview(profile: Profile, content: D.CvContent, templateId: string | null | undefined) {
  const [pages, setPages] = useState<string[]>([])
  const [busy, setBusy] = useState(true)
  const [failed, setFailed] = useState(false)
  const turn = useRef(0)
  const first = useRef(true)
  useEffect(() => {
    const mine = ++turn.current
    setBusy(true)
    const timer = setTimeout(
      async () => {
        try {
          // Loaded on first draw: the PDF engine is big, and a server render never needs it.
          const [{ renderCvPdfBytes }, { renderPdfPages }] = await Promise.all([
            import('@lazyhundred/cv'),
            import('@lazyhundred/cv/preview'),
          ])
          const urls = await renderPdfPages(renderCvPdfBytes(profile, content, templateId), 1000, 8)
          if (mine !== turn.current) return
          setPages(urls)
          setFailed(false)
        } catch (e) {
          console.warn('[lazyhundred] CV preview:', e)
          if (mine === turn.current) setFailed(true)
        } finally {
          if (mine === turn.current) setBusy(false)
        }
      },
      first.current ? 0 : 400,
    )
    first.current = false
    return () => clearTimeout(timer)
  }, [profile, content, templateId])
  return { pages, busy, failed }
}

function Preview({ pages, busy, failed, t }: { pages: string[]; busy: boolean; failed: boolean; t: EditorText }) {
  return (
    <div className="sticky top-[72px] rounded-xl bg-(--band) p-3 @min-[860px]:max-h-[calc(100vh-96px)] @min-[860px]:overflow-y-auto">
      <div className="mb-2 flex h-5 items-center justify-end gap-1.5 text-[12px] text-(--muted-foreground)">
        {busy && pages.length > 0 && (
          <>
            <LoaderCircle size={13} className="animate-spin" />
            {t.updating}
          </>
        )}
      </div>
      {failed && <p className="m-0 mb-2 rounded-md bg-(--warning-soft) px-3 py-2 text-[12.5px] text-(--warning)">{t.previewFailed}</p>}
      {pages.length === 0 && !failed ? (
        <div className="grid aspect-[210/297] place-items-center rounded-[3px] bg-white">
          <LoaderCircle size={20} className="animate-spin text-(--muted-foreground)" />
        </div>
      ) : (
        <div className={cx('grid gap-3 transition-opacity', busy && 'opacity-90')}>
          {pages.map((src, i) => (
            <img
              key={i}
              src={src}
              alt=""
              className="block w-full rounded-[3px] bg-white shadow-[0_1px_2px_rgb(10_22_51/0.06),0_8px_24px_-12px_rgb(10_22_51/0.18)]"
            />
          ))}
        </div>
      )}
    </div>
  )
}

type BlockProps = {
  draft: D.Draft
  change: (fn: (d: D.Draft) => D.Draft) => void
  t: EditorText
  locale: string
  focusId: string | null
  setFocusId: (id: string | null) => void
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="rounded-xl border border-(--border) bg-(--background) px-3 py-3.5 @min-[480px]:px-4">
      <h3 className="m-0 mb-2 px-1.5 text-[11px] font-semibold tracking-[0.08em] text-(--muted-foreground) uppercase">
        {title}
      </h3>
      {children}
    </section>
  )
}

function Blocks({ draft, change, t, locale, focusId, setFocusId }: BlockProps) {
  const id = draft.profile.identity
  const jobs = D.shownJobs(draft)
  const hidden = D.hiddenJobs(draft)
  const schools = D.shownSchools(draft)
  const hiddenSchools = D.hiddenSchools(draft)
  const suggestions = D.skillSuggestions(draft)

  return (
    <>
      <Section title={t.you}>
        <div className="grid grid-cols-2 gap-1">
          <Field
            value={id.firstName}
            placeholder={t.firstName}
            aria-label={t.firstName}
            onChange={(v) => change((d) => D.setIdentity(d, 'firstName', v))}
            className="text-xl font-semibold tracking-[-0.01em]"
          />
          <Field
            value={id.lastName}
            placeholder={t.lastName}
            aria-label={t.lastName}
            onChange={(v) => change((d) => D.setIdentity(d, 'lastName', v))}
            className="text-xl font-semibold tracking-[-0.01em]"
          />
        </div>
        <Field
          value={draft.content.headline}
          placeholder={t.headline}
          aria-label={t.headline}
          onChange={(v) => change((d) => D.setContent(d, { headline: v }))}
          className="text-[15px] text-(--muted-foreground)"
        />
        <div className="mt-1 grid grid-cols-[repeat(auto-fill,minmax(210px,1fr))] gap-0.5">
          {(
            [
              ['email', Mail, t.email],
              ['phone', Phone, t.phone],
              ['location', MapPin, t.location],
            ] as const
          ).map(([key, Icon, label]) => (
            <label key={key} className="flex min-w-0 items-center gap-1 pl-1.5">
              <Icon size={14} className="shrink-0 text-(--muted-foreground)" />
              <Field
                value={id[key]}
                placeholder={label}
                aria-label={label}
                type={key === 'email' ? 'email' : key === 'phone' ? 'tel' : 'text'}
                onChange={(v) => change((d) => D.setIdentity(d, key, v))}
                className="text-[13px]"
              />
            </label>
          ))}
        </div>
      </Section>

      <Section title={t.summary}>
        <Text
          value={draft.content.summary}
          placeholder={t.summaryPlaceholder}
          aria-label={t.summary}
          onChange={(v) => change((d) => D.setContent(d, { summary: v }))}
          className="text-[13.5px]"
        />
      </Section>

      <Section title={t.highlights}>
        <Lines
          items={draft.content.highlights}
          onChange={(highlights) => change((d) => D.setContent(d, { highlights }))}
          placeholder={t.highlightPlaceholder}
          addLabel={t.addLine}
          removeLabel={t.remove}
          dragLabel={t.drag}
        />
      </Section>

      <Section title={t.experience}>
        <div className="-mt-1 mb-1">
          <AddButton
            onClick={() =>
              change((d) => {
                const [next, newId] = D.addJob(d)
                setFocusId(newId)
                return next
              })
            }
          >
            {t.addJob}
          </AddButton>
        </div>
        <div className="grid divide-y divide-(--border)">
          {jobs.map(({ job, bullets }, i) => (
            <div key={job.id} className="group/block py-3 first:pt-1 last:pb-1">
              <div className="flex items-start gap-1">
                <div className="min-w-0 flex-1">
                  <Field
                    autoFocus={focusId === job.id}
                    onFocus={() => focusId === job.id && setFocusId(null)}
                    value={job.title}
                    placeholder={t.jobTitle}
                    aria-label={t.jobTitle}
                    onChange={(v) => change((d) => D.setJob(d, job.id, { title: v }))}
                    className="text-[15px] font-semibold"
                  />
                  <div className="flex flex-wrap">
                    <Field
                      value={job.company}
                      placeholder={t.company}
                      aria-label={t.company}
                      onChange={(v) => change((d) => D.setJob(d, job.id, { company: v }))}
                      inline
                      className="min-w-[14ch] flex-[2] text-[13.5px]"
                    />
                    <Field
                      value={job.location ?? ''}
                      placeholder={t.jobLocation}
                      aria-label={t.jobLocation}
                      onChange={(v) => change((d) => D.setJob(d, job.id, { location: v }))}
                      inline
                      className="min-w-[12ch] flex-1 text-[13px] text-(--muted-foreground)"
                    />
                  </div>
                </div>
                <div className="flex">
                  <BlockAction label={t.moveUp} disabled={i === 0} onClick={() => change((d) => D.moveJob(d, job.id, -1))}>
                    <ArrowUp size={14} />
                  </BlockAction>
                  <BlockAction
                    label={t.moveDown}
                    disabled={i === jobs.length - 1}
                    onClick={() => change((d) => D.moveJob(d, job.id, 1))}
                  >
                    <ArrowDown size={14} />
                  </BlockAction>
                  <BlockAction
                    label={jobs.length > 1 ? t.hide : t.keepOneJob}
                    disabled={jobs.length <= 1}
                    onClick={() => change((d) => D.hideJob(d, job.id))}
                  >
                    <EyeOff size={14} />
                  </BlockAction>
                </div>
              </div>
              <Dates
                t={t}
                locale={locale}
                value={job}
                onChange={(patch) => change((d) => D.setJob(d, job.id, patch))}
              />
              <div className="mt-1">
                <Lines
                  items={bullets}
                  onChange={(next) => change((d) => D.setBullets(d, job.id, next))}
                  placeholder={t.bulletPlaceholder}
                  addLabel={t.addLine}
                  removeLabel={t.remove}
                  dragLabel={t.drag}
                />
              </div>
            </div>
          ))}
        </div>
        <LeftOff
          t={t}
          items={hidden.map((w) => ({ id: w.id, name: [w.title, w.company].filter(Boolean).join(' · ') || t.untitledJob }))}
          onPutBack={(jobId) => change((d) => D.showJob(d, jobId))}
        />
      </Section>

      <Section title={t.skills}>
        <Chips
          items={draft.content.skills}
          onChange={(skills) => change((d) => D.setContent(d, { skills }))}
          placeholder={t.addSkill}
          removeLabel={t.remove}
        />
        {suggestions.length > 0 && (
          <div className="mt-3 px-1.5">
            <p className="m-0 mb-1.5 text-[12px] text-(--muted-foreground)">{t.fromYourProfile}</p>
            <div className="flex flex-wrap gap-1.5">
              {suggestions.map((name) => (
                <button
                  key={name}
                  type="button"
                  onClick={() => change((d) => D.setContent(d, { skills: [...d.content.skills, name] }))}
                  className="cursor-pointer rounded-md border border-dashed border-(--input) px-2 py-0.5 text-[12.5px] text-(--muted-foreground) hover:border-(--brand) hover:bg-(--brand-soft) hover:text-(--brand-strong)"
                >
                  + {name}
                </button>
              ))}
            </div>
          </div>
        )}
      </Section>

      <Section title={t.education}>
        <div className="-mt-1 mb-1">
          <AddButton
            onClick={() =>
              change((d) => {
                const [next, newId] = D.addSchool(d)
                setFocusId(newId)
                return next
              })
            }
          >
            {t.addEducation}
          </AddButton>
        </div>
        <div className="grid divide-y divide-(--border)">
          {schools.map((e) => (
            <div key={e.id} className="group/block py-3 first:pt-1 last:pb-1">
              <div className="flex items-start gap-1">
                <div className="min-w-0 flex-1">
                  <Field
                    autoFocus={focusId === e.id}
                    onFocus={() => focusId === e.id && setFocusId(null)}
                    value={e.degree}
                    placeholder={t.degree}
                    aria-label={t.degree}
                    onChange={(v) => change((d) => D.setSchool(d, e.id, { degree: v }))}
                    className="text-[14.5px] font-semibold"
                  />
                  <div className="flex flex-wrap">
                    <Field
                      value={e.school}
                      placeholder={t.school}
                      aria-label={t.school}
                      onChange={(v) => change((d) => D.setSchool(d, e.id, { school: v }))}
                      inline
                      className="min-w-[14ch] flex-[2] text-[13.5px]"
                    />
                    <Field
                      value={e.fieldOfStudy ?? ''}
                      placeholder={t.field}
                      aria-label={t.field}
                      onChange={(v) => change((d) => D.setSchool(d, e.id, { fieldOfStudy: v }))}
                      inline
                      className="min-w-[12ch] flex-1 text-[13px] text-(--muted-foreground)"
                    />
                  </div>
                </div>
                <BlockAction label={t.hide} onClick={() => change((d) => D.hideSchool(d, e.id))}>
                  <EyeOff size={14} />
                </BlockAction>
              </div>
              <div className="flex flex-wrap items-center gap-x-1 pl-1.5 text-[12.5px] text-(--muted-foreground)">
                <MonthYear
                  withMonth={false}
                  year={e.startYear}
                  onChange={(_, y) => change((d) => D.setSchool(d, e.id, { startYear: y }))}
                  locale={locale}
                  monthLabel={t.month}
                  yearLabel={t.from}
                />
                <span aria-hidden>–</span>
                <MonthYear
                  withMonth={false}
                  year={e.endYear}
                  onChange={(_, y) => change((d) => D.setSchool(d, e.id, { endYear: y }))}
                  locale={locale}
                  monthLabel={t.month}
                  yearLabel={t.to}
                />
              </div>
            </div>
          ))}
        </div>
        <LeftOff
          t={t}
          items={hiddenSchools.map((e) => ({ id: e.id, name: [e.degree, e.school].filter(Boolean).join(' · ') || t.untitledSchool }))}
          onPutBack={(schoolId) => change((d) => D.showSchool(d, schoolId))}
        />
      </Section>
    </>
  )
}

/** From and to, or "still here". */
function Dates({
  t,
  locale,
  value,
  onChange,
}: {
  t: EditorText
  locale: string
  value: { startMonth?: number; startYear?: number; endMonth?: number; endYear?: number; isCurrent: boolean }
  onChange: (patch: Partial<typeof value>) => void
}) {
  return (
    <div className="flex flex-wrap items-center gap-x-1 pl-1.5 text-[12.5px] text-(--muted-foreground)">
      <MonthYear
        month={value.startMonth}
        year={value.startYear}
        onChange={(m, y) => onChange({ startMonth: m, startYear: y })}
        locale={locale}
        monthLabel={t.month}
        yearLabel={t.year}
      />
      <span aria-hidden>–</span>
      {!value.isCurrent && (
        <MonthYear
          month={value.endMonth}
          year={value.endYear}
          onChange={(m, y) => onChange({ endMonth: m, endYear: y })}
          locale={locale}
          monthLabel={t.month}
          yearLabel={t.year}
        />
      )}
      <label className="ml-1 inline-flex cursor-pointer items-center gap-1.5 rounded-md px-1.5 py-1 hover:bg-(--muted)">
        <input
          type="checkbox"
          checked={value.isCurrent}
          onChange={(e) =>
            onChange(e.target.checked ? { isCurrent: true, endMonth: undefined, endYear: undefined } : { isCurrent: false })
          }
          className="size-3.5 cursor-pointer accent-(--brand)"
        />
        {t.current}
      </label>
    </div>
  )
}

/** Entries the profile has and this CV leaves off, to put back. */
function LeftOff({ t, items, onPutBack }: { t: EditorText; items: { id: string; name: string }[]; onPutBack: (id: string) => void }) {
  if (!items.length) return null
  return (
    <div className="mt-2 border-t border-dashed border-(--border) px-1.5 pt-3">
      <p className="m-0 mb-1 text-[12px] text-(--muted-foreground)">{t.notOnCv}</p>
      <ul className="m-0 grid list-none gap-0.5 p-0">
        {items.map((item) => (
          <li key={item.id} className="flex items-center gap-2 text-[13px] text-(--muted-foreground)">
            <span className="min-w-0 flex-1 truncate">{item.name}</span>
            <button
              type="button"
              onClick={() => onPutBack(item.id)}
              className="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-md px-1.5 py-1 text-[12.5px] font-medium text-(--brand-strong) hover:bg-(--brand-soft)"
            >
              <Eye size={13} />
              {t.putBack}
            </button>
          </li>
        ))}
      </ul>
    </div>
  )
}
