/**
 * A CV's upload and its reading into the profile, shared by the CVs page and the profile wizard's CV step.
 * Uploading goes to POST /app/cvs, which comes back to the page it was sent from. An uploaded CV is read into
 * the profile once, by us alone (resumes/read.go): `learning` while we read it, `pending` while the server
 * has no AI yet (read once it has), then `done`, or `failed` (no readable text, e.g. a scan).
 */
import { Link } from '@inertiajs/react'
import { AlertCircleIcon } from 'lucide-react'
import { Spinner } from '@/components/app/page'
import { Badge } from '@/components/ui/badge'
import { useT, type Messages } from '@/i18n'
import { useAction } from '@/lib/actions'
import { pageHref } from '@/lib/me'
import { useState } from 'react'
import { RESUME_MAX_BYTES, type ReadingAdded, type ReadingStatus, type Resume, type ResumeStatus } from '@/types/account'
import type { Mood } from './logo'

/** A queued CV or a paused check can sit for a long time. Loop only while actively reading. */
export function readingMood(status: ReadingStatus, slow: boolean): Mood {
  if (status === 'failed') return 'concerned'
  if (status === 'done') return 'excited'
  return status === 'pending' || slow ? 'sleepy' : 'thinking'
}

/** Why a picked file can't be a CV (an error code the words know), or null when it can. */
export function cvFileProblem(file: File): keyof Messages['errors'] | null {
  if (file.type !== 'application/pdf' && !/\.pdf$/i.test(file.name)) return 'FILE_TYPE_NOT_ALLOWED'
  if (file.size > RESUME_MAX_BYTES) return 'FILE_TOO_LARGE'
  return null
}

/** Uploads a PDF as a CV, named after its file. Resolves with that name. */
export function useCvUpload() {
  const action = useAction((input: { file: File; label: string; isDefault: boolean }) => ({
    method: 'post' as const,
    url: '/cvs',
    data: input,
    files: true,
  }))
  return {
    ...action,
    upload: async (file: File, isDefault: boolean) => {
      const label = file.name.replace(/\.pdf$/i, '').trim() || file.name
      const page = await action.mutateAsync({ file, label, isDefault })
      return { label, page }
    },
  }
}

/** Where an uploaded CV's reading stands, as a small badge beside its name. Nothing for a CV we don't read. */
export function CvReadBadge({ status }: { status: ResumeStatus | null }) {
  const t = useT().cvs
  if (status === 'learning')
    return (
      <Badge className="border-transparent bg-brand-soft text-brand-strong">
        <Spinner className="size-3" />
        {t.readBadgeLearning}
      </Badge>
    )
  if (status === 'failed')
    return (
      <Badge className="border-transparent bg-tint text-warning">
        <AlertCircleIcon className="size-3" aria-hidden="true" />
        {t.readBadgeFailed}
      </Badge>
    )
  return null
}

/** What the reading means for the person, in a short line under the CV's details. */
export function CvReadNote({ id, status, added, profileHref = pageHref('/profile') }: { profileHref?: string; id: string; status: ResumeStatus | null; added: ReadingAdded | null }) {
  const t = useT().cvs
  const retry = useAction<void>(() => ({ method: 'post' as const, url: `/cvs/${id}/read` }))
  if (status === 'learning') return <p className="text-sm text-muted-foreground">{t.readLearning}</p>
  if (status === 'done') {
    if (!added) return <p className="text-sm text-muted-foreground">{t.readDone}</p>
    return (
      <div className="mt-0.5 space-y-1.5">
        <AddedSummary added={added} />
        <Link href={profileHref} className="inline-block text-sm font-medium underline-offset-4 hover:underline">
          {t.readDoneLink}
        </Link>
      </div>
    )
  }
  if (status === 'pending') return <p className="text-sm text-muted-foreground">{t.readPending}</p>
  if (status === 'failed')
    return (
      <p className="text-sm text-warning">
        {t.readFailed}{' '}
        <button
          type="button"
          disabled={retry.isPending}
          className="font-medium underline-offset-4 hover:underline disabled:opacity-60"
          onClick={() => retry.mutate()}
        >
          {t.tryAgain}
        </button>
      </p>
    )
  return null
}

/** The parts of a reading, each with what it added: a count and, where there are names, the names. */
function addedParts(a: ReadingAdded, t: Messages['cvs']) {
  const names = (list: string[] | null) => list ?? []
  return [
    { key: 'skills', label: t.addSkills, count: names(a.skills).length, items: names(a.skills) },
    { key: 'jobs', label: t.addJobs, count: names(a.jobs).length, items: names(a.jobs) },
    { key: 'bullets', label: t.addBullets, count: a.bullets, items: [] },
    { key: 'details', label: t.addDetails, count: a.details, items: [] },
    { key: 'education', label: t.addEducation, count: names(a.education).length, items: names(a.education) },
    { key: 'languages', label: t.addLanguages, count: names(a.languages).length, items: names(a.languages) },
    { key: 'certifications', label: t.addCertificates, count: names(a.certifications).length, items: names(a.certifications) },
    { key: 'links', label: t.addLinks, count: names(a.links).length, items: names(a.links) },
    { key: 'industries', label: t.addIndustries, count: names(a.industries).length, items: names(a.industries) },
    { key: 'headline', label: t.addHeadline, count: a.headline ? 1 : 0, items: [] },
    { key: 'summary', label: t.addSummary, count: a.summary ? 1 : 0, items: [] },
  ].filter((p) => p.count > 0)
}

/** What a CV's reading added to the profile: a chip per part with its count, and the names on request. */
export function AddedSummary({ added }: { added: ReadingAdded }) {
  const t = useT().cvs
  const [open, setOpen] = useState(false)
  const parts = addedParts(added, t)
  if (parts.length === 0) return <p className="text-sm text-muted-foreground">{t.addedNothing}</p>
  const named = parts.some((p) => p.items.length > 0)
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-1.5">
        {parts.map((p) => (
          <span key={p.key} className="rounded-md bg-success-soft px-1.5 py-0.5 text-xs font-medium text-success">
            {p.label}
            {p.key === 'headline' || p.key === 'summary' ? '' : ` +${p.count}`}
          </span>
        ))}
        {named && (
          <button
            type="button"
            aria-expanded={open}
            className="text-xs font-medium text-muted-foreground underline-offset-4 hover:underline"
            onClick={() => setOpen(!open)}
          >
            {open ? t.addedHide : t.addedSee}
          </button>
        )}
      </div>
      {open && (
        <dl className="space-y-1 text-sm">
          {parts
            .filter((p) => p.items.length > 0)
            .map((p) => (
              <div key={p.key} className="flex gap-2">
                <dt className="w-24 shrink-0 text-muted-foreground">{p.label}</dt>
                <dd className="min-w-0 flex-1">{p.items.join(', ')}</dd>
              </div>
            ))}
        </dl>
      )}
    </div>
  )
}

/** On the profile: what the newest CV's reading added, until the person has seen it. */
export function AddedBanner({ cv }: { cv: Resume | null }) {
  const t = useT().cvs
  const seen = useAction<void>(() => ({ method: 'post' as const, url: `/cvs/${cv?.id}/seen` }))
  if (!cv || cv.status !== 'done' || !cv.added || cv.addedSeen) return null
  return (
    <section className="mb-4 rounded-xl border bg-card px-5 py-4">
      <div className="flex items-start justify-between gap-3">
        <h2 className="text-sm font-medium">{t.addedBannerTitle(cv.label)}</h2>
        <button
          type="button"
          disabled={seen.isPending}
          className="shrink-0 text-sm font-medium text-muted-foreground underline-offset-4 hover:underline disabled:opacity-60"
          onClick={() => seen.mutate()}
        >
          {t.addedDismiss}
        </button>
      </div>
      <div className="mt-2">
        <AddedSummary added={cv.added} />
      </div>
    </section>
  )
}
