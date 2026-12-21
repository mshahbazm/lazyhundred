import { Link, usePage } from '@inertiajs/react'
import { FORMATS, TEMPLATES, getTemplate, templateFormat } from '@lazyhundred/cv/catalogue'
import { normalizeProfile } from '@lazyhundred/shared/profile'
import { ArrowLeftIcon } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { PageHeader } from '@/components/app/page'
import { ShellCrumbs } from '@/components/app/shell-slots'
import type { SignInProvider } from '@/components/app/sign-in-form'
import type { CvContent } from '@/components/cvs/draw'
import { NewCv, Redesign, type TailorJob } from '@/components/cvs/new-cv'
import { Start } from '@/components/cvs/start'
import {
  TemplatePicker,
  Thumbnail,
  formatOf,
  slugs,
  previewsFor,
  templateName,
  type Format,
} from '@/components/cvs/template-picker'
import { useT } from '@/i18n'
import { hasProAccess, pageHref, useMaybeMe } from '@/lib/me'
import type { Resume, SavedProfile, UploadedResume } from '@/types/account'

type Props = {
  format?: Format
  profile?: SavedProfile | null
  providers?: SignInProvider[]
  upload?: UploadedResume | null
  tailorJob?: TailorJob | null
  resume?: Resume
  content?: CvContent
}

export default function CvBuilder({
  format: section,
  profile: saved,
  providers = [],
  upload,
  tailorJob,
  resume,
  content,
}: Props) {
  const t = useT().cvs
  const me = useMaybeMe()
  const query = new URL(usePage().url, window.location.origin).searchParams
  const [file, setFile] = useState<File | null>(null)
  const connected = query.get('connected') === '1'
  useEffect(() => {
    if (connected && me && window.history.length === 1) window.close()
  }, [connected, me])
  const profile = useMemo(() => saved && normalizeProfile(saved.data), [saved])
  const ready = !!profile && (!!resume || !!profile.identity.firstName.trim())
  const preview = useMemo(() => previewsFor(ready ? { profile, content } : null), [profile, content, ready])
  const job = hasProAccess(me) ? (tailorJob ?? null) : null
  const current = resume ? getTemplate(resume.templateId ?? undefined) : undefined
  const filter = query.get('format')
  const format =
    section ??
    (filter === 'all' || filter === 'standard' || filter === 'continental' || filter === 'europass'
      ? filter
      : current
        ? formatOf(current)
        : 'all')
  const selected = TEMPLATES.find(
    (tpl) => tpl.id === query.get('template') && (format === 'all' || formatOf(tpl) === format),
  )
  const home = format === 'home'
  const meta = t.pages[format]
  const title = resume ? t.changeDesign : meta.title
  // From an uploaded CV's "Edit in a design": only the choice of template is left to make.
  const editing = !resume && ready && query.get('edit') === 'upload'
  // The upload being rebuilt, kept through the template pages so the new CV links back to it.
  const from = (!resume && query.get('from')) || undefined
  const reading = upload?.status === 'learning'
  const href = (filter: Format, id?: string) => {
    const params = new URLSearchParams()
    let base = '/cvs/new'
    if (resume) {
      base = `/cvs/${resume.id}/design`
      params.set('format', filter)
    } else if (filter !== 'all' && filter !== 'home') base += '/' + filter
    if (job) params.set('tailor', job.id)
    if (from) {
      params.set('edit', 'upload')
      params.set('from', from)
    }
    if (id) params.set('template', id)
    return pageHref(base) + (params.size ? '?' + params : '')
  }
  const expects = FORMATS.find((f) => (selected ? templateFormat(selected) === f.id : slugs[f.id] === format))?.expects
  const warning = ready && expects?.some((field) => !profile.identity[field])
  const start = !resume && (
    <Start
      providers={providers}
      file={file}
      setFile={setFile}
      upload={upload}
      ready={ready}
      template={selected?.id}
      returnTo={href(format, selected?.id)}
    />
  )

  if (connected && me) return <PageHeader title={t.returnTab} />
  return (
    <>
      {!home && (
        <ShellCrumbs
          crumbs={[
            ...(!resume && format !== 'all'
              ? [{ label: t.pages.all.title, to: job ? '/cvs/new?tailor=' + job.id : '/cvs/new' }]
              : []),
            { label: title },
          ]}
        />
      )}
      {!home && (
        <Link
          className="mb-5 inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground"
          href={selected ? href(format) : pageHref('/cvs')}
        >
          <ArrowLeftIcon className="size-4" />
          {selected ? t.designTitle : t.title}
        </Link>
      )}
      {selected ? (
        <div className="grid items-start gap-6 lg:grid-cols-[1fr_1.15fr] lg:gap-10">
          <div className="grid min-w-0 gap-5">
            <PageHeader
              className="mb-0"
              title={templateName(t, selected.id)}
              description={ready ? t.designHint : t.sample}
            />
            {warning && <p className="rounded-lg bg-warning-soft p-3 text-sm text-warning">{t.formatWarn}</p>}
            {start}
            {ready &&
              !file &&
              !reading &&
              (resume && content ? (
                <Redesign resume={resume} content={content} profile={profile} templateId={selected.id} />
              ) : (
                <NewCv profile={profile} templateId={selected.id} job={job} from={from} />
              ))}
          </div>
          <div className="rounded-2xl bg-band p-4">
            <Thumbnail id={selected.id} preview={preview} large />
          </div>
        </div>
      ) : (
        <>
          <PageHeader
            className="mb-5"
            title={editing ? t.pickTemplate : title}
            description={
              editing
                ? t.editUploadHint
                : resume
                  ? resume.label || t.untitled
                  : job
                    ? t.forThisJob([job.title, job.company].filter(Boolean).join(' · '))
                    : ready && format === 'all'
                      ? t.designHint
                      : meta.description
            }
          />
          {!me && !file && (
            <section className="mb-7" aria-labelledby="cv-steps">
              <h2 id="cv-steps" className="mb-3 text-sm font-semibold text-muted-foreground">
                {t.stepsTitle}
              </h2>
              <ol className="grid gap-3 sm:grid-cols-3">
                {t.steps.map((step, i) => (
                  <li key={step} className="flex gap-3 rounded-xl border bg-background p-4 text-sm">
                    <span className="grid size-6 shrink-0 place-items-center rounded-full bg-brand-soft text-xs font-semibold text-brand-strong">
                      {i + 1}
                    </span>
                    {step}
                  </li>
                ))}
              </ol>
            </section>
          )}
          {!editing && <div className="mb-7">{start}</div>}
          {warning && <p className="mb-4 rounded-lg bg-warning-soft p-3 text-sm text-warning">{t.formatWarn}</p>}
          {!file && home && <h2 className="mb-3 text-lg font-semibold">{t.designTitle}</h2>}
          {!file && <TemplatePicker format={format} current={current?.id} preview={preview} href={href} />}
          {!me && !file && (
            <div className="mt-10 divide-y border-y">
              {[
                [t.costQuestion, t.costAnswer],
                [t.editQuestion, t.editAnswer],
                [t.importQuestion, t.importAnswer],
                ...(format === 'europass' ? [[t.europassQuestion, t.europassAnswer]] : []),
              ].map(([question, answer]) => (
                <details className="py-4" key={question}>
                  <summary className="cursor-pointer font-medium">{question}</summary>
                  <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{answer}</p>
                </details>
              ))}
            </div>
          )}
        </>
      )}
    </>
  )
}
