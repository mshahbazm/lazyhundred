import { useEffect, useRef, useState } from 'react'
import { useAccount } from '../hooks'
import { usePlan } from '../live'
import { useContent } from '../../i18n'
import { failureText } from '../../i18n/failure'
import { cn } from '../../lib/cn'
import { BigChoice, Body, Button, Checkbox, Chip, ChipInput, FIELD, Icon, Label, Pill, ScreenHead, Sheet, Textarea, TopBar, useStack } from '../ui'
import { Profile, ResumeVariant, base64ToBytes, profileStarted } from '../../lib/types'
import * as account from '../../lib/account'
import * as cvs from '../../lib/account/cvs'
import { renderPdfPages, renderPdfThumbnail } from '../../lib/pdfText'
import { masterContent, renderCvPdf } from '@lazyhundred/cv'
import { FORMATS, type FormatId, type ResumeTemplate, TEMPLATES, type TemplateTag, templateFormat } from '@lazyhundred/cv/catalogue'
import { showToast } from '../toast'
import { StartWithCv } from '../wizards/startWithCv'
import { CvReading, uploadCv } from '../wizards/cv'
import type { tMerged } from '../../i18n/content'

/** "Modern clean" → "Modern clean (2)" when the name is taken. */
function uniqueLabel(base: string, existing: { label: string }[]): string {
  if (!existing.some((r) => r.label === base)) return base
  let n = 2
  while (existing.some((r) => r.label === `${base} (${n})`)) n++
  return `${base} (${n})`
}

/** Localized descriptive style name for a template id. */
function styleName(t: tMerged<'resumes'>, id: string): string {
  const names: Record<string, string> = {
    harvard: t.tplHarvard, atlas: t.tplAtlas, onyx: t.tplOnyx, azure: t.tplAzure,
    meridian: t.tplMeridian, regent: t.tplRegent, pivot: t.tplPivot, coral: t.tplCoral,
    ivory: t.tplIvory, slate: t.tplSlate, amber: t.tplAmber, mint: t.tplMint,
    europass: t.tplEuropass, lebenslauf: t.tplLebenslauf,
    'europass-classic': t.tplEuropassClassic, 'europass-modern': t.tplEuropassModern,
    'europass-timeline': t.tplEuropassTimeline, 'europass-progress': t.tplEuropassProgress,
    'europass-accent': t.tplEuropassAccent, 'europass-elegant': t.tplEuropassElegant,
  }
  return names[id] ?? id
}

export function ResumesTab({
  onGoProfile,
  onFillByHand,
}: {
  /** The Profile tab, where a missing name gets added. */
  onGoProfile: () => void
  /** "Or fill it in by hand": the profile wizard's basics. */
  onFillByHand: () => void
}) {
  const t = useContent('resumes')
  const { plan } = usePlan()
  const nav = useStack()
  const [sheetOpen, setSheetOpen] = useState(false)
  const [resumes] = useAccount('resumes')
  const [profile, , profileLoaded] = useAccount('profile')
  const fileRef = useRef<HTMLInputElement>(null)

  const [jobText, setJobText] = useState('')
  const [tailorNote, setTailorNote] = useState('')
  const [busyStep, setBusyStep] = useState('')
  const [err, setErr] = useState('')
  const [gaps, setGaps] = useState<string[]>([])
  /** Label of the CV that tailoring just produced — drives the result screen. */
  const [justMade, setJustMade] = useState('')
  /** CV awaiting a delete confirmation. Tailored ones cost an AI call to
   *  remake, and Delete sits in a row of harmless links. */
  const [deleting, setDeleting] = useState<string | null>(null)
  // Which generation is waiting on a template pick.
  const [picking, setPicking] = useState<'master' | 'tailor' | null>(null)

  // Every mutation runs against the LIVE list via account.update — the list in
  // this closure may be stale (a reading that just finished, a second add in
  // quick succession), and read-modify-write against it loses entries.
  const removeResume = (id: string) => void account.update('resumes', (list) => list.filter((x) => x.id !== id))
  const makeDefault = (id: string) =>
    void account.update('resumes', (list) => list.map((x) => ({ ...x, isDefault: x.id === id })))
  // Our backend reads uploaded CVs into the profile: follow the ones it hasn't finished.
  // And CVs it made while nobody looked (tailored by the person's AI app): drawn now.
  useEffect(() => {
    void account.followReadings().catch((e) => console.warn('[shortlisted] CV reading:', e))
    void cvs.drawWaiting()
  }, [])
  // Tags are suggested by our reading, but the user owns them — edit, add, remove.
  const setTags = (id: string, tags: string[]) =>
    void account.update('resumes', (list) => list.map((x) => (x.id === id ? { ...x, tags } : x)))

  // Same shape as generateMaster and runTailor: busy state up front, errors
  // surfaced, busy cleared in finally. This one used to do none of it, so a
  // big PDF looked frozen and a failed write showed nothing at all — the
  // caller is `void onUpload(f)`, so a rejection here vanished silently.
  const onUpload = async (file: File) => {
    setErr('')
    setBusyStep(t.uploading)
    try {
      const id = await uploadCv(file)
      showToast(t.cvReady)
      // Our backend reads it: tags it and adds what's new to the profile. The card shows how far it got.
      void account.awaitReading(id).catch((e) => console.warn('[shortlisted] CV reading:', e))
    } catch (e) {
      setErr(failureText(t, e))
    } finally {
      setBusyStep('')
    }
  }

  // Our backend makes the CV (its content, from the saved profile); it is drawn here.
  const generateMaster = async (templateId: string) => {
    setErr('')
    setBusyStep(t.working)
    try {
      await cvs.buildMaster(templateId, uniqueLabel(styleName(t, templateId), await account.get('resumes')))
      showToast(t.cvReady)
    } catch (e) {
      setErr(failureText(t, e))
    } finally {
      setBusyStep('')
    }
  }

  // Our AI writes it on the server (about a minute); then it is drawn here.
  // The note is for this CV only: nothing in it is saved to the profile.
  const runTailor = async (templateId: string) => {
    setErr('')
    setGaps([])
    setBusyStep(t.writingCv)
    try {
      const made = await cvs.tailor({ jobText, templateId, note: tailorNote.trim() || undefined })
      showToast(t.cvReady)
      setGaps(made.content?.gaps ?? [])
      setJobText('')
      setTailorNote('')
      // An AI call just ran — show what came back rather than dropping the
      // user on a list and hoping they spot the new row.
      setJustMade(made.label)
      nav.push('done')
    } catch (e) {
      setErr(failureText(t, e))
    } finally {
      setBusyStep('')
    }
  }

  const onPickTemplate = (templateId: string) => {
    const action = picking
    setPicking(null)
    if (action === 'master') void generateMaster(templateId)
    if (action === 'tailor') void runTailor(templateId)
  }

  const download = (r: ResumeVariant) => {
    const a = document.createElement('a')
    a.href = `data:application/pdf;base64,${r.dataBase64}`
    a.download = r.fileName
    a.click()
  }

  const [editingCv, setEditingCv] = useState<string | null>(null)
  const [editingTags, setEditingTags] = useState<string | null>(null)
  const [preview, setPreview] = useState<{ label: string; pages: string[] } | null>(null)
  const openPreview = async (r: ResumeVariant) => {
    setPreview({ label: r.label, pages: [] })
    try {
      const pages = await renderPdfPages(base64ToBytes(r.dataBase64), 660)
      setPreview((cur) => (cur?.label === r.label ? { label: r.label, pages } : cur))
    } catch {
      setPreview(null)
    }
  }

  const hasProfile = profileStarted(profile)
  // A CV without a name on it is no use, so building one needs it first.
  const hasName = !!profile.identity.firstName.trim()

  const hiddenFileInput = (
    <input
      ref={fileRef} type="file" accept="application/pdf" className="hidden"
      onChange={(e) => {
        const f = e.target.files?.[0]
        if (f) void onUpload(f)
        e.target.value = ''
      }}
    />
  )

  // What the AI call bought. The gaps live here rather than on the list,
  // because this is the moment the honesty claim actually lands.
  if (nav.screen === 'done') {
    const made = resumes.find((r) => r.label === justMade)
    return (
      <>
        <ScreenHead title={t.cvReady} onBack={() => nav.reset()} backLabel={t.back} />
        <Body screen={nav.screen}>
          <div className="flex flex-col items-center gap-[7px] px-1 pt-2.5 pb-0.5 text-center">
            <div className="mb-[5px] grid size-[42px] place-items-center rounded-full bg-good-bg text-good"><Icon name="check" /></div>
            <div className="text-base font-[650] tracking-[-0.01em]">{justMade}</div>
            <div className="max-w-[32ch] text-[12.5px] leading-normal text-muted">{t.tailoredBody}</div>
          </div>
          <div className="grid grid-cols-2 gap-2">
            <Button variant="ghost" disabled={!made} onClick={() => made && void openPreview(made)}>
              {t.previewLabel}
            </Button>
            <Button disabled={!made} onClick={() => { if (made) makeDefault(made.id); nav.reset() }}>
              {t.makeDefault}
            </Button>
          </div>
          {gaps.length > 0 && (
            <div className="flex flex-col gap-2 rounded-card border border-warn-line bg-warn-bg p-3">
              <div className="text-[12.5px] font-[650] text-warn">{t.gapsShort}</div>
              <div className="-mt-[5px] text-[11.5px] leading-[1.45] text-warn opacity-85">{t.gapsKeptOff}</div>
              <div className="flex flex-wrap gap-1.5">
                {gaps.map((g, i) => <Chip key={i} tone="amber">{g}</Chip>)}
              </div>
            </div>
          )}
        </Body>
        {preview && <PreviewSheet preview={preview} onClose={() => setPreview(null)} t={t} />}
      </>
    )
  }

  // Step one of tailoring: the posting. The style picker is step two, and only
  // then does the AI run.
  if (nav.screen === 'tailor' && plan?.limits.dailyCvs) {
    return (
      <>
        <ScreenHead title={t.tailorTitle} onBack={nav.back} backLabel={t.back} right={t.stepOf} />
        <Body screen={nav.screen}>
          <div className="text-sm font-semibold text-fg">{t.theJob}</div>
          <Textarea className={"min-h-[110px] resize-y leading-normal"}
            rows={6}
            placeholder={t.pasteJobPlaceholder}
            value={jobText}
            onChange={(e) => setJobText(e.target.value)}
          />
          <div className="flex flex-col gap-[7px]">
            <div className="text-[12.5px] font-semibold">{t.anythingToAdd} <span className="font-medium text-faint">{t.optionalLabel}</span></div>
            <Textarea
              rows={2}
              placeholder={t.tailorNotePlaceholder}
              value={tailorNote}
              onChange={(e) => setTailorNote(e.target.value)}
            />
            <div className="text-[11.5px] leading-[1.45] text-faint">{t.tailorNoteHint}</div>
          </div>
          <Button size="lg" disabled={!!busyStep || jobText.trim().length < 80}
            onClick={() => setPicking('tailor')}
          >
            {busyStep ? t.working : t.nextPickStyle}
          </Button>
          {busyStep && <p className="my-1 text-[13px] text-muted">{busyStep}</p>}
          {err && <p className="my-1 text-[13px] text-bad">{err}</p>}
          {picking && (picking === 'master' || !!plan?.limits.dailyCvs) && <TemplatePicker profile={profile} onPick={onPickTemplate} onCancel={() => setPicking(null)} />}
        </Body>
      </>
    )
  }

  return (
    <>
      <TopBar title={t.title} />
      {/* Nothing below the bar until the profile is read: which of the two
          states to show depends on it. */}
      {profileLoaded && (
      <Body screen={nav.screen}>
        {hasProfile ? (
          <>
            <Button size="lg" onClick={() => setSheetOpen(true)} disabled={!!busyStep}>
              <Icon name="plus" /> {busyStep ? t.working : t.newCv}
            </Button>
            <p className="m-0 text-[12.5px] leading-normal text-muted">{t.hint}</p>
          </>
        ) : (
          // No profile: building and tailoring have nothing to work from, so
          // offer the upload that creates the profile.
          <StartWithCv note={t.startHint} onFillByHand={onFillByHand} />
        )}
        {busyStep && <p className="my-1 text-[13px] text-muted">{busyStep}</p>}
        {err && <p className="my-1 text-[13px] text-bad">{err}</p>}

        {hasProfile && resumes.length === 0 && <div className="px-3 py-[26px] text-center text-[13px] text-faint">{t.emptyList}</div>}
        {resumes.length > 0 && (
          <div className="flex flex-col gap-[9px]">
            {resumes.map((r) => (
              <div key={r.id} className={cn('flex flex-col gap-2 rounded-card border p-3', r.isDefault ? 'border-good/25 bg-gradient-to-b from-good-bg/50 to-bg' : 'border-line')}>
                <div className="flex items-center gap-2">
                  <span className="min-w-0 flex-1 truncate text-[13.5px] font-[650]">{r.label}</span>
                  {r.isDefault && <Pill tone="good">{t.defaultChip}</Pill>}
                  {r.source === 'uploaded' && !r.isDefault && <Pill>{t.fromUploadTitle}</Pill>}
                </div>
                {r.source === 'uploaded' && (r.status === 'pending' || r.status === 'learning' || r.status === 'failed') ? (
                  <CvReading status={r.status} />
                ) : r.status === 'writing' ? (
                  <p className="m-0 text-[12.5px] text-muted">{t.writingCv}</p>
                ) : r.status === 'failed' ? (
                  <p className="m-0 text-[12.5px] text-bad">{t.writeFailed}</p>
                ) : r.tags.length > 0 ? (
                  <div className="flex flex-wrap gap-[5px]">
                    {r.tags.slice(0, 3).map((tag) => <Chip key={tag}>{tag}</Chip>)}
                  </div>
                ) : null}
                <div className="flex flex-wrap gap-[13px] pt-0.5">
                  {r.dataBase64 && <Button variant="link" onClick={() => void openPreview(r)}>{t.previewLabel}</Button>}
                  {r.dataBase64 && <Button variant="link" onClick={() => download(r)}>{t.pdf}</Button>}
                  <Button variant="link" onClick={() => setEditingTags(r.id)}>{t.editTags}</Button>
                  {r.content && !r.status && <Button variant="link" onClick={() => setEditingCv(r.id)}>{t.contentsLabel}</Button>}
                  {!r.isDefault && r.dataBase64 && <Button variant="link" onClick={() => makeDefault(r.id)}>{t.makeDefault}</Button>}
                  <Button variant="link" className="text-faint" onClick={() => setDeleting(r.id)}>{t.deleteLabel}</Button>
                </div>
              </div>
            ))}
          </div>
        )}

      </Body>
      )}

      {/* One button, then the question — so nobody burns an AI call by accident. */}
      {sheetOpen && (
        <Sheet
          title={t.newCv}
          sub={t.newCvWhere}
          closeLabel={t.cancel}
          onClose={() => setSheetOpen(false)}
        >
          {/* Only what works right now. The sheet opens only with a profile;
              without a name on it, "build" sends you to add one. Tailoring goes last:
              it's an AI call per job, and every job in Jobs offers it too. */}
          <BigChoice
            title={t.fromProfileTitle}
            sub={hasName ? t.fromProfileSub : t.fromProfileNeedsName}
            onClick={() => {
              setSheetOpen(false)
              if (hasName) setPicking('master')
              else onGoProfile()
            }}
          />
          <BigChoice
            title={t.fromUploadTitle}
            sub={t.fromUploadSub}
            onClick={() => { setSheetOpen(false); fileRef.current?.click() }}
          />
          {!!plan?.limits.dailyCvs && <BigChoice
            title={t.fromJobTitle}
            sub={t.fromJobSub}
            onClick={() => { setSheetOpen(false); nav.push('tailor') }}
          />}
        </Sheet>
      )}

      {deleting && (
        <Sheet
          title={t.removeCvTitle}
          sub={t.removeCvWarning}
          closeLabel={t.cancel}
          onClose={() => setDeleting(null)}
        >
          <Button variant="destructive" wide onClick={() => {
              removeResume(deleting)
              setDeleting(null)
            }}
          >
            {t.deleteLabel}
          </Button>
        </Sheet>
      )}

      {hiddenFileInput}
      {picking && (picking === 'master' || !!plan?.limits.dailyCvs) && <TemplatePicker profile={profile} onPick={onPickTemplate} onCancel={() => setPicking(null)} />}

      {editingTags && (() => {
        const r = resumes.find((x) => x.id === editingTags)
        if (!r) return null
        return (
          <Sheet title={t.editTags} sub={t.editTagsHint} closeLabel={t.done} onClose={() => setEditingTags(null)}>
            <ChipInput
              items={r.tags}
              placeholder={t.addTagPlaceholder}
              removeLabel={t.remove}
              onChange={(tags) => setTags(r.id, tags)}
            />
          </Sheet>
        )
      })()}

      {editingCv && (() => {
        const r = resumes.find((x) => x.id === editingCv)
        return r?.content ? <ContentsEditor r={r} profile={profile} onClose={() => setEditingCv(null)} /> : null
      })()}

      {preview && <PreviewSheet preview={preview} onClose={() => setPreview(null)} t={t} />}
    </>
  )
}

/** Rendered pages of a stored CV — what you preview is exactly what gets sent. */
function PreviewSheet({
  preview,
  onClose,
  t,
}: {
  preview: { label: string; pages: string[] }
  onClose: () => void
  t: tMerged<'resumes'>
}) {
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/35 p-4" onClick={onClose}>
      <div className="max-h-[90vh] w-full max-w-[680px] overflow-y-auto rounded-xl bg-bg p-4 shadow-[0_16px_48px_rgba(10,22,51,0.2)]" onClick={(e) => e.stopPropagation()}>
        <h3>{preview.label}</h3>
        {preview.pages.length === 0 && <p className="my-1 text-[13px] text-muted">{t.working}</p>}
        {preview.pages.map((p, i) => (
          <img key={i} src={p} alt="" />
        ))}
        <Button variant="ghost" wide onClick={onClose}>{t.done}</Button>
      </div>
    </div>
  )
}

export function TemplatePicker({
  profile,
  onPick,
  onCancel,
}: {
  profile: Profile
  onPick: (id: string) => void
  onCancel: () => void
}) {
  const t = useContent('resumes')
  // FORMAT is the user-facing filter (a few tags); styles are browsed within it.
  const [format, setFormat] = useState<FormatId>('ats')
  // Rendered previews live as long as the picker does — filter clicks reuse them.
  const cache = useRef(new Map<string, string>())
  const shown = TEMPLATES.filter((tpl) => templateFormat(tpl) === format)

  const tagLabel: Record<TemplateTag, string> = {
    engineering: t.tagEngineering, data: t.tagData, marketing: t.tagMarketing, sales: t.tagSales,
    finance: t.tagFinance, consulting: t.tagConsulting, legal: t.tagLegal, healthcare: t.tagHealthcare,
    education: t.tagEducation, creative: t.tagCreative, operations: t.tagOperations, hr: t.tagHr,
    executive: t.tagExecutive, student: t.tagStudent,
  }

  // What the chosen format wants but the profile is missing — a soft warning,
  // never a block (per the format's `expects`).
  const fmt = FORMATS.find((f) => f.id === format)
  const missing = fmt ? fmt.expects.filter((k) => !profile.identity[k]) : []

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/35 p-4" onClick={onCancel}>
      <div className="max-h-[88vh] w-full max-w-[640px] overflow-y-auto rounded-xl bg-bg p-4 shadow-[0_16px_48px_rgba(10,22,51,0.2)]" onClick={(e) => e.stopPropagation()}>
        <h3>{t.pickStyleTitle}</h3>
        <p className="m-0 text-[12.5px] leading-normal text-muted">{t.pickStyleHint}</p>
        <div className="my-3 flex flex-wrap gap-[6px]">
          {FORMATS.map((f) => (
            <button
              key={f.id}
              className={cn(
                'cursor-pointer rounded-full border px-3 py-[5px] text-[12px] font-semibold',
                format === f.id ? 'border-primary bg-primary text-primary-fg' : 'border-line bg-transparent text-muted hover:bg-hover',
              )}
              onClick={() => setFormat(f.id)}
            >
              {t[f.labelKey]}
            </button>
          ))}
        </div>
        {missing.length > 0 && (
          <p className="mb-2 rounded-md bg-warn-bg px-2.5 py-1.5 text-[11.5px] leading-snug text-warn">{t.formatWarn}</p>
        )}
        <div className="mb-3 flex flex-col gap-4">
          {shown.map((tpl) => (
            <button key={tpl.id} className="flex cursor-pointer flex-col gap-1.5 rounded-[9px] border border-transparent p-1 text-left" onClick={() => onPick(tpl.id)}>
              <PdfThumb tpl={tpl} profile={profile} cache={cache.current} />
              <div className="flex flex-col gap-0.5 px-0.5">
                <span className="text-[12.5px] font-semibold text-fg">{styleName(t, tpl.id)}</span>
                <span className="text-[11px] text-muted">{tpl.tags.slice(0, 2).map((tg) => tagLabel[tg]).join(' · ')}</span>
              </div>
            </button>
          ))}
        </div>
        <Button variant="ghost" wide onClick={onCancel}>{t.cancel}</Button>
      </div>
    </div>
  )
}

/**
 * "What this CV shows": tick work entries and skills in or out. Content only
 * ever comes from the profile; every toggle draws the PDF again here and
 * stores it with the new content — no AI involved.
 */
function ContentsEditor({ r, profile, onClose }: { r: ResumeVariant; profile: Profile; onClose: () => void }) {
  const t = useContent('resumes')
  const content = r.content!
  const skillOn = (name: string) => content.skills.some((s) => s.toLowerCase() === name.toLowerCase())
  // Profile skills first, plus any content-only skills (e.g. added via note).
  const allSkills = [
    ...profile.skills.map((s) => s.name),
    ...content.skills.filter((s) => !profile.skills.some((p) => p.name.toLowerCase() === s.toLowerCase())),
  ]

  const apply = (next: NonNullable<ResumeVariant['content']>) => {
    void cvs.drawCv(r.id, { content: next }).catch((e) => showToast(failureText(t, e)))
  }

  const toggleWork = (workId: string) => {
    const included = content.work.some((w) => w.sourceId === workId)
    if (included && content.work.length === 1) return // a CV needs at least one job
    let work
    if (included) {
      work = content.work.filter((w) => w.sourceId !== workId)
    } else {
      const order = new Map(profile.work.map((w, i) => [w.id, i]))
      const src = profile.work.find((w) => w.id === workId)
      if (!src) return
      work = [...content.work, { sourceId: workId, bullets: src.highlights }].sort(
        (a, b) => (order.get(a.sourceId) ?? 99) - (order.get(b.sourceId) ?? 99),
      )
    }
    apply({ ...content, work })
  }

  const toggleSkill = (name: string) => {
    const skills = skillOn(name)
      ? content.skills.filter((s) => s.toLowerCase() !== name.toLowerCase())
      : [...content.skills, name]
    apply({ ...content, skills })
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/35 p-4" onClick={onClose}>
      <div className="max-h-[90vh] w-full max-w-[680px] overflow-y-auto rounded-xl bg-bg p-4 shadow-[0_16px_48px_rgba(10,22,51,0.2)]" onClick={(e) => e.stopPropagation()}>
        <h3>{r.label}</h3>
        <p className="mt-0 mb-2.5 text-xs leading-[1.45] text-faint">{t.contentsHint}</p>
        <div className="mb-1 text-sm font-semibold text-fg">{t.contentsWork}</div>
        {profile.work.map((w) => {
          const on = content.work.some((x) => x.sourceId === w.id)
          return (
            <Checkbox
              key={w.id}
              label={`${w.title}${w.company ? ` · ${w.company}` : ''}`}
              checked={on}
              disabled={on && content.work.length === 1}
              onChange={() => toggleWork(w.id)}
            />
          )
        })}
        <div className="mt-3 mb-1 text-sm font-semibold text-fg">{t.contentsSkills}</div>
        <div className="grid grid-cols-2">
          {allSkills.map((name) => (
            <Checkbox key={name} label={name} checked={skillOn(name)} onChange={() => toggleSkill(name)} />
          ))}
        </div>
        <div className="h-2.5" />
        <Button variant="ghost" size="sm" onClick={onClose}>{t.done}</Button>
      </div>
    </div>
  )
}

/** Live preview: the user's OWN profile rendered by the real PDF engine. */
function PdfThumb({
  tpl,
  profile,
  cache,
}: {
  tpl: ResumeTemplate
  profile: Profile
  cache: Map<string, string>
}) {
  const [src, setSrc] = useState(cache.get(tpl.id) ?? '')

  useEffect(() => {
    if (cache.has(tpl.id)) return
    let alive = true
    void (async () => {
      try {
        const b64 = renderCvPdf(profile, masterContent(profile), tpl.id)
        const url = await renderPdfThumbnail(base64ToBytes(b64), 560)
        if (!alive) return
        cache.set(tpl.id, url)
        setSrc(url)
      } catch {
        // Preview failure is cosmetic — the card stays pickable.
      }
    })()
    return () => {
      alive = false
    }
  }, [tpl.id]) // eslint-disable-line react-hooks/exhaustive-deps

  return <div className="aspect-[210/280] overflow-hidden rounded-[5px] border border-line bg-white">{src && <img src={src} alt="" />}</div>
}
