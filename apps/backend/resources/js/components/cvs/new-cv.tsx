/** Only a chosen design can create a CV. It opens in the editor, which draws the PDF from the saved content. */
import { Link, router } from '@inertiajs/react'
import { cvReady, type Profile } from '@lazyhundred/shared/profile'
import { useState } from 'react'
import { flash } from '@/components/app/flash'
import { InlineError, Spinner } from '@/components/app/page'
import { Button, buttonVariants } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { useT } from '@/i18n'
import { useAction } from '@/lib/actions'
import { hasProAccess, pageHref, useMe } from '@/lib/me'
import type { Resume } from '@/types/account'
import { drawAndStore, type CvContent } from './draw'
import { templateName } from './template-picker'

export type TailorJob = { id: string; title: string; company: string }

export function NewCv({
  profile,
  templateId,
  job,
  from,
}: {
  profile: Profile
  templateId: string
  job: TailorJob | null
  /** The uploaded CV this rebuilds ("Edit in a design"). */
  from?: string
}) {
  const t = useT()
  const pro = hasProAccess(useMe())
  const ready = cvReady(profile)
  const [tailoring, setTailoring] = useState(!!job && pro)
  const [jobText, setJobText] = useState('')
  const [note, setNote] = useState('')
  const build = useAction<void>(() => ({
    method: 'post',
    url: '/cvs/master',
    data: { templateId, label: templateName(t.cvs, templateId), ...(from ? { fromResumeId: from } : {}) },
  }))
  const tailor = useAction<void>(() => ({
    method: 'post',
    url: '/cvs/tailored',
    data: { templateId, ...(job ? { jobId: job.id } : { jobText }), note },
  }))
  if (!tailoring)
    return (
      <div className="grid gap-3">
        <p className="text-sm text-muted-foreground">{t.cvs.fromProfileBody}</p>
        {ready ? (
          <Button size="lg" disabled={build.isPending} onClick={() => build.mutate()}>
            {build.isPending && <Spinner />}
            {t.cvs.create}
          </Button>
        ) : (
          <>
            <p className="text-sm text-warning">{t.cvs.needsProfile}</p>
            <Link href={pageHref('/profile')} className={buttonVariants({ size: 'lg' })}>
              {t.jobs.completeProfile}
            </Link>
          </>
        )}
        <InlineError error={build.error} />
        {pro && ready ? (
          <Button variant="outline" disabled={build.isPending} onClick={() => setTailoring(true)}>
            {t.cvs.forJob}
          </Button>
        ) : !pro ? (
          <Link href={pageHref('/pro')} className={buttonVariants({ variant: 'outline' })}>
            {t.cvs.forJob} · {t.settings.plans.pro}
          </Link>
        ) : null}
      </div>
    )
  return (
    <div className="grid gap-4">
      <p className="text-sm text-muted-foreground">{t.cvs.forJobBody}</p>
      {job ? (
        <p className="rounded-lg bg-brand-wash px-3 py-2 text-sm font-medium">
          {t.cvs.forThisJob([job.title, job.company].filter(Boolean).join(' · '))}
        </p>
      ) : (
        <div className="grid gap-2">
          <Label htmlFor="cv-job-text">{t.cvs.jobTextLabel}</Label>
          <Textarea
            id="cv-job-text"
            rows={7}
            value={jobText}
            maxLength={60000}
            placeholder={t.cvs.jobTextPlaceholder}
            onChange={(e) => setJobText(e.target.value)}
          />
        </div>
      )}
      <div className="grid gap-2">
        <Label htmlFor="cv-note">{t.cvs.noteLabel}</Label>
        <Textarea
          id="cv-note"
          rows={2}
          maxLength={2000}
          value={note}
          placeholder={t.cvs.notePlaceholder}
          onChange={(e) => setNote(e.target.value)}
        />
        <p className="text-sm text-muted-foreground">{t.cvs.noteHint}</p>
      </div>
      {!ready && <p className="text-sm text-warning">{t.cvs.needsProfile}</p>}
      <InlineError error={tailor.error} />
      <Button
        disabled={tailor.isPending || !ready || (!job && jobText.trim().length < 80)}
        onClick={() => tailor.mutate(undefined, { onSuccess: () => flash(t.cvs.tailoringStarted) })}
      >
        {tailor.isPending && <Spinner />}
        {t.jobs.tailorCv}
      </Button>
      {!job && (
        <Button variant="outline" disabled={tailor.isPending} onClick={() => setTailoring(false)}>
          {t.cvs.back}
        </Button>
      )}
    </div>
  )
}

export function Redesign({
  resume,
  content,
  profile,
  templateId,
}: {
  resume: Resume
  content: CvContent
  profile: Profile
  templateId: string
}) {
  const t = useT().cvs
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const current = templateId === resume.templateId
  return (
    <div className="grid gap-3">
      <p className="break-words font-medium">{resume.label || t.untitled}</p>
      <Button
        disabled={busy || current}
        onClick={async () => {
          setBusy(true)
          setError(null)
          try {
            await drawAndStore(resume.id, profile, resume.label, content, templateId)
            flash(t.designChanged)
            router.visit(pageHref(`/cvs/${resume.id}/edit`))
          } catch (e) {
            setError(e)
          } finally {
            setBusy(false)
          }
        }}
      >
        {busy && <Spinner />}
        {current ? t.currentDesign : t.changeDesign}
      </Button>
      <InlineError error={error} />
    </div>
  )
}
