/** Pieces the job list, the saved list and one job share: the company logo, the save button, the badges, a row. */
import { Link, router } from '@inertiajs/react'
import { BookmarkIcon, CheckIcon, LockKeyholeIcon, MapPinIcon } from 'lucide-react'
import { memo, useEffect, useState } from 'react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useT } from '@/i18n'
import { cn } from '@/lib/cn'
import { jobLink } from '@/lib/job-navigation'
import { pageHref, useMaybeMe } from '@/lib/me'
import type { JobSummary, ListedJob, LockedJob } from '@/types/jobs'
import { isNew, useJobFormat } from './format'

/** The company's logo, or its first letter on a quiet tile when it has none (or it fails to load). */
export function CompanyLogo({ name, url, className }: { name: string; url: string | null; className?: string }) {
  const [failed, setFailed] = useState(false)
  const box = cn('grid size-10 shrink-0 place-items-center overflow-hidden rounded-lg border bg-background', className)
  if (url && !failed)
    return (
      <span className={box}>
        <img
          src={url}
          alt=""
          loading="lazy"
          referrerPolicy="no-referrer"
          className="size-full object-contain p-1"
          onError={() => setFailed(true)}
        />
      </span>
    )
  return (
    <span
      aria-hidden="true"
      className={cn(box, 'border-transparent bg-tint text-sm font-semibold text-muted-foreground uppercase')}
    >
      {name.trim().slice(0, 1) || '?'}
    </span>
  )
}

/**
 * Save / Saved. `label`: a button with words; otherwise an icon button. It shows the change at once;
 * the request reloads only the shared props (the list keeps its pages), and a failure puts the
 * button back.
 */
export function SaveButton({
  job,
  label,
  labelClassName,
  className,
}: {
  job: Pick<JobSummary, 'id' | 'title' | 'saved'>
  label?: boolean
  /** Classes for the label's words ("sr-only sm:not-sr-only": the icon alone where room is short). */
  labelClassName?: string
  className?: string
}) {
  const t = useT().jobs
  const [saved, setSaved] = useState(job.saved)
  const [failed, setFailed] = useState(false)
  // A fresh answer from the server (another tab, a reload) wins.
  useEffect(() => setSaved(job.saved), [job.saved])
  const toggle = () => {
    const next = !saved
    setSaved(next)
    setFailed(false)
    const fail = () => {
      setSaved(!next)
      setFailed(true)
      return false
    }
    const options = {
      preserveScroll: true,
      preserveState: true,
      only: ['auth'],
      onError: fail,
      onHttpException: fail,
      onNetworkError: fail,
    }
    if (next) router.post(pageHref(`/jobs/${job.id}/save`), {}, options)
    else router.delete(pageHref(`/jobs/${job.id}/save`), options)
  }
  const name = saved ? t.unsaveJob(job.title) : t.saveJob(job.title)
  const icon = <BookmarkIcon className={cn(saved && 'fill-brand text-brand')} />
  if (label)
    return (
      <Button
        variant="outline"
        aria-pressed={saved}
        onClick={toggle}
        className={className}
        title={failed ? (saved ? t.unsaveFailed : t.saveFailed) : undefined}
      >
        {icon}
        <span className={labelClassName}>{saved ? t.saved : t.save}</span>
      </Button>
    )
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <Button
            variant="ghost"
            size="icon"
            aria-label={name}
            aria-pressed={saved}
            onClick={toggle}
            className={className}
          >
            {icon}
          </Button>
        }
      />
      <TooltipContent>{failed ? (saved ? t.unsaveFailed : t.saveFailed) : saved ? t.unsave : t.save}</TooltipContent>
    </Tooltip>
  )
}

/** New, Reposted, Open 90+ days, Closed: each with a sentence saying what it means. */
export function JobBadges({
  job,
  closed,
}: {
  job: Pick<JobSummary, 'earlyAccessDays' | 'datePosted' | 'firstSeenAt' | 'reposted' | 'longOpen'>
  closed?: boolean
}) {
  const { jobs: t, support } = useT()
  const badges = [
    !closed &&
      !!job.earlyAccessDays && {
        key: 'earlyAccess',
        label: support.earlyAccess,
        hint: support.early(job.earlyAccessDays),
        tone: 'bg-brand-soft text-brand-strong',
      },
    closed && { key: 'closed', label: t.closed, hint: t.closedHint, tone: 'bg-destructive/10 text-destructive' },
    !closed &&
      !job.earlyAccessDays &&
      isNew(job) && { key: 'new', label: t.new, hint: t.newHint, tone: 'bg-brand-soft text-brand-strong' },
    job.reposted && { key: 'reposted', label: t.reposted, hint: t.repostedHint, tone: 'bg-warning-soft text-warning' },
    job.longOpen && { key: 'long', label: t.longOpen, hint: t.longOpenHint, tone: 'bg-tint text-muted-foreground' },
  ].filter((b) => !!b)
  if (!badges.length) return null
  return (
    <>
      {badges.map((b) => (
        <Tooltip key={b.key}>
          <TooltipTrigger
            render={<Badge className={cn('cursor-default border-transparent', b.tone)}>{b.label}</Badge>}
          />
          <TooltipContent className="max-w-64">{b.hint}</TooltipContent>
        </Tooltip>
      ))}
    </>
  )
}

/**
 * One job in the list: logo, title and company; then pay (green, first, since it decides most),
 * remote as a small tag, where, and who can apply (green when it includes the reader's country).
 * The right edge holds only when and the save button (signed in), so the details stay together on
 * any width. The whole row opens the job.
 */
export const JobRow = memo(function JobRow({
  job,
  country,
}: {
  job: ListedJob | LockedJob
  country?: string
}) {
  const { jobs: t, support } = useT()
  const locked = 'ageHours' in job
  const f = useJobFormat()
  const signedIn = !!useMaybeMe()
  const workplace = f.workplace(job.workplaceType)
  const places = locked ? job.country && f.regionName(job.country) : f.places(job)
  const remote = job.workplaceType === 'REMOTE'
  // Hybrid / on-site read as part of the place ("Hybrid, Chennai"); remote gets its own tag.
  const where = remote
    ? places
    : workplace && places?.toLowerCase().includes(workplace.toLowerCase())
      ? places
      : [workplace, places].filter(Boolean).join(', ')
  const who = f.whoCanApply(job.applicantLocations, country)
  const openToReader =
    !!country && (job.applicantLocations.includes(country) || job.applicantLocations.includes('WORLDWIDE'))
  const pay = f.salary(job.salary)
  const kind = !locked && job.employer.kind
  const when = locked ? undefined : (job.datePosted ?? job.firstSeenAt)
  const age = locked ? f.age(job.ageHours) : f.ago(job.datePosted ?? job.firstSeenAt)
  const title =
    locked && !job.title
      ? job.category && job.category !== 'other'
        ? t.categories[job.category]
        : support.opportunity
      : job.title
  return (
    <li
      className={cn(
        'group relative flex items-start gap-3.5 px-4 py-4 transition-colors sm:px-5',
        locked ? 'bg-brand-wash hover:bg-brand-soft' : 'hover:bg-band/60',
      )}
    >
      {locked ? (
        <span className="mt-0.5 grid size-10 shrink-0 place-items-center rounded-lg bg-brand-soft text-brand-strong">
          <LockKeyholeIcon aria-hidden className="size-4.5" />
        </span>
      ) : (
        <CompanyLogo name={job.employer.name} url={job.employer.logoUrl} className="mt-0.5" />
      )}
      <div className="min-w-0 flex-1">
        <Link
          href={locked ? pageHref('/pro') : job.path}
          aria-label={locked ? [title, support.unlock].join(' · ') : undefined}
          {...(locked ? {} : jobLink('board'))}
          className="font-medium leading-snug outline-none data-loading:text-brand-strong after:absolute after:inset-0 after:content-[''] focus-visible:underline"
        >
          {title}
        </Link>
        {locked ? (
          <p className="mt-0.5 flex items-center gap-2.5 text-sm font-medium text-brand-strong">
            {/* Decorative only. Locked previews never contain the employer. */}
            <span
              aria-hidden="true"
              className="pointer-events-none flex min-w-8 max-w-24 flex-1 gap-1.5 text-muted-foreground/45 blur-[3px]"
            >
              <span className="h-2.5 flex-[3] rounded-sm bg-current" />
              <span className="h-2.5 flex-[2] rounded-sm bg-current" />
            </span>
            <span className="group-hover:underline">{support.unlock}</span>
          </p>
        ) : (
          <p className="mt-0.5 truncate text-sm text-muted-foreground">
            {job.employer.name}
            {(kind === 'agency' || kind === 'staffing' || kind === 'marketplace') && (
              <span className="text-muted-foreground/80"> ({t[kind]})</span>
            )}
          </p>
        )}
        <div className="mt-2 flex flex-wrap items-center gap-x-3.5 gap-y-1.5 text-xs text-muted-foreground">
          {pay && <span className="text-sm font-medium text-success tabular-nums">{pay}</span>}
          {remote && (
            <span className="rounded-md bg-brand-soft px-1.5 py-0.5 font-medium text-brand-strong">{workplace}</span>
          )}
          {where && (
            <span className="inline-flex min-w-0 items-center gap-1">
              <MapPinIcon className="size-3.5 shrink-0" aria-hidden="true" />
              <span className="truncate">{where}</span>
            </span>
          )}
          {who && <span className={cn(openToReader && 'font-medium text-success')}>{who}</span>}
          <time dateTime={when} className="sm:hidden">
            {age}
          </time>
          {locked ? (
            <>
              {!job.title && job.seniority && <span>{t.seniorities[job.seniority]}</span>}
              {job.skills.length > 0 && <span>{job.skills.join(' · ')}</span>}
              <Badge className="border-transparent bg-brand-soft text-brand-strong">{support.earlyAccess}</Badge>
            </>
          ) : (
            <span className="relative z-10 flex flex-wrap gap-1.5">
              <JobBadges job={job} />
            </span>
          )}
        </div>
        {!locked && signedIn && job.recommended && !!job.matchedSkills?.length && (
          <p className="mt-2 flex items-start gap-1.5 text-[0.8125rem] wrap-anywhere text-brand-strong">
            <CheckIcon className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
            {t.skillOverlap(job.matchedSkills.join(', '))}
          </p>
        )}
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <time dateTime={when} className="hidden text-xs text-muted-foreground tabular-nums sm:block">
          {age}
        </time>
        {!locked && signedIn && <SaveButton job={job} className="relative z-10 -my-1.5 -mr-2" />}
      </div>
    </li>
  )
})
