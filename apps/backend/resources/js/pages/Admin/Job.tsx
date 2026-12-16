/** Admin: one job, every stored field: the posting as we read it, then how we hold it (internal bookkeeping). */
import { Link } from '@inertiajs/react'
import { ExternalLinkIcon } from 'lucide-react'
import { useState } from 'react'
import { Block, Chips, Field, Fields, humanize, StateDot, useFormat, wordFor } from '@/components/admin/kit'
import { Button } from '@/components/ui/button'
import { useT } from '@/i18n'
import { cn } from '@/lib/cn'
import { pageHref } from '@/lib/me'
import type { Job } from '@/types/admin'

const place = (p: { addressLocality?: string; addressRegion?: string; addressCountry?: string }) =>
  [p.addressLocality, p.addressRegion, p.addressCountry].filter(Boolean).join(', ')

export default function AdminJob({ job }: { job: Job }) {
  const t = useT()
  const j = t.admin.job
  const f = useFormat()
  const [whole, setWhole] = useState(false)
  const pay = job.salary
  return (
    <div className="space-y-10">
      <header className="space-y-2">
        <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
          <StateDot tone={job.status === 'open' ? 'good' : 'quiet'}>
            {job.status === 'open' ? t.admin.common.open : t.admin.common.closed}
          </StateDot>
          {job.company && (
            <Link
              href={pageHref(`/admin/companies/${job.company.id}`)}
              className="underline-offset-4 hover:text-foreground hover:underline"
            >
              {job.company.name}
            </Link>
          )}
          <span className="font-mono text-xs">{job.source}</span>
        </p>
        <h1 className="text-2xl font-semibold tracking-tight text-balance">{job.title}</h1>
        <p className="flex flex-wrap gap-4 text-sm">
          <a
            href={job.url}
            target="_blank"
            rel="noreferrer noopener"
            className="inline-flex items-center gap-1 text-brand underline-offset-4 hover:underline"
          >
            {j.page}
            <ExternalLinkIcon className="size-3" />
          </a>
          {job.applyUrl && job.applyUrl !== job.url && (
            <a
              href={job.applyUrl}
              target="_blank"
              rel="noreferrer noopener"
              className="inline-flex items-center gap-1 text-brand underline-offset-4 hover:underline"
            >
              {j.applyPage}
              <ExternalLinkIcon className="size-3" />
            </a>
          )}
        </p>
      </header>

      <Block title={j.posting}>
        <Fields>
          <Field label={j.places}>{job.locations.length ? job.locations.map(place).join('; ') : null}</Field>
          <Field label={t.admin.jobs.countries}>
            {job.countries.length ? <Chips values={job.countries} max={20} /> : null}
          </Field>
          <Field label={j.whoCanApply}>
            {job.applicantLocations?.length ? <Chips values={job.applicantLocations} max={20} /> : null}
          </Field>
          <Field label={t.admin.jobs.workplace}>
            {job.workplaceType && t.admin.jobs.workplaces[job.workplaceType]}
          </Field>
          <Field label={t.admin.jobs.category}>{job.category && wordFor(t.jobs.categories, job.category)}</Field>
          <Field label={j.seniority}>{job.seniority && wordFor(t.jobs.seniorities, job.seniority)}</Field>
          <Field label={j.employment}>{job.employmentType?.map((v) => wordFor(t.jobs.types, v)).join(', ')}</Field>
          <Field label={j.pay}>
            {pay &&
              `${pay.min != null ? f.n(pay.min) : '…'} – ${pay.max != null ? f.n(pay.max) : '…'} ${pay.currency ?? ''}${pay.unit ? ` ${wordFor(t.jobs.per, pay.unit)}` : ''}`}
          </Field>
          <Field label={j.hours}>{job.workHours}</Field>
          <Field label={j.experience}>{job.experienceYears}</Field>
          <Field label={j.education}>{job.educationLevel && humanize(job.educationLevel)}</Field>
          <Field label={j.visa}>{job.visaSponsorship && humanize(job.visaSponsorship)}</Field>
          <Field label={j.department}>{job.department}</Field>
          <Field label={j.industry}>{job.industry}</Field>
          <Field label={j.hiringFor}>{job.hiringFor}</Field>
          <Field label={j.language}>{job.language}</Field>
          <Field label={j.posted}>{job.datePosted && f.date(job.datePosted)}</Field>
          <Field label={j.validThrough}>{job.validThrough && f.date(job.validThrough)}</Field>
          <Field label={j.skills} wide>
            {job.skills?.length ? job.skills.join(', ') : null}
          </Field>
        </Fields>
      </Block>

      <Block
        title={j.descriptionTitle}
        actions={
          job.description.length > 1200 ? (
            <Button variant="ghost" size="sm" onClick={() => setWhole((w) => !w)} aria-expanded={whole}>
              {whole ? j.hideText : j.showText}
            </Button>
          ) : undefined
        }
      >
        <div className={cn('relative overflow-hidden rounded-xl border bg-muted/40 p-4', !whole && 'max-h-72')}>
          <p className="max-w-[80ch] text-sm whitespace-pre-wrap text-foreground/90">{job.description || '—'}</p>
          {!whole && job.description.length > 1200 && (
            <div className="pointer-events-none absolute inset-x-0 bottom-0 h-16 bg-gradient-to-t from-muted to-transparent" />
          )}
        </div>
      </Block>

      <Block title={j.trackingTitle}>
        <Fields>
          <Field label={j.board}>
            <span className="font-mono text-xs">
              {job.board.source}:{job.board.slug}
            </span>
          </Field>
          <Field label={j.boardState}>
            {humanize(job.board.status)}
            {job.board.lastOkAt && (
              <span className="text-xs text-muted-foreground"> ({f.dateTime(job.board.lastOkAt)})</span>
            )}
          </Field>
          <Field label={j.identifier} mono>
            {job.identifier}
          </Field>
          <Field label={j.firstSeen}>{f.dateTime(job.firstSeenAt)}</Field>
          <Field label={j.preExisting}>
            {job.preExisting == null ? j.preExistingUnknown : job.preExisting ? t.admin.common.yes : t.admin.common.no}
          </Field>
          <Field label={j.lastSeen}>{f.dateTime(job.lastSeenAt)}</Field>
          <Field label={j.missed}>{f.n(job.missedChecks)}</Field>
          <Field label={j.closedAt}>{job.closedAt && f.dateTime(job.closedAt)}</Field>
          <Field label={j.reopened}>{job.reopenedAt && f.dateTime(job.reopenedAt)}</Field>
          <Field label={j.updated}>{f.dateTime(job.updatedAt)}</Field>
          <Field label={j.created}>{f.dateTime(job.createdAt)}</Field>
          <Field label={j.repostOf} mono>
            {job.repostOf && (
              <Link href={pageHref(`/admin/jobs/${job.repostOf}`)} className="underline-offset-4 hover:underline">
                {job.repostOf}
              </Link>
            )}
          </Field>
          <Field label={j.fingerprint} mono wide>
            {job.fingerprint}
          </Field>
          <Field label={j.listingHash} mono wide>
            {job.listingHash}
          </Field>
          <Field label={j.contentHash} mono wide>
            {job.contentHash}
          </Field>
          <Field label={j.stated} mono wide>
            {job.stated && <pre className="text-xs whitespace-pre-wrap">{JSON.stringify(job.stated, null, 2)}</pre>}
          </Field>
        </Fields>
      </Block>

      <Block title={j.peopleTitle}>
        <Fields>
          <Field label={j.saves}>{f.n(job.saves)}</Field>
          <Field label={j.applications}>{f.n(job.applications)}</Field>
          <Field label={j.prepared}>{f.n(job.prepared)}</Field>
        </Fields>
      </Block>
    </div>
  )
}
