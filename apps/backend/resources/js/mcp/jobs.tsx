import { Check, ChevronRight, Monitor, UserRound } from 'lucide-react'
import { CompanyLogo, JobFacts, Listing } from '../components/jobs/listing'
import { formatPay } from '../components/jobs/pay'
import type {
  JobSummary,
  JobDetail,
  JobWorkplaceType,
  EarlyAccess,
  ListJobsQuery,
} from '../../../../../packages/shared/src/contracts/jobs'
import type { JobFit } from '../../../../../packages/shared/src/contracts/fit'
import type { SavedJob } from '../../../../../packages/shared/src/contracts/saved-jobs'
import { Button, QueueButton, Empty, External, Progress, useApp, type Results } from './ui'

function join(parts: (string | null | undefined | number)[]) {
  return parts.filter(Boolean).join(' · ')
}
function Facts({ job, detail = false }: { job: JobSummary | EarlyAccess['previews'][number]; detail?: boolean }) {
  const { t } = useApp()
  const types: Record<JobWorkplaceType, string> = { REMOTE: t.remote, HYBRID: t.hybrid, ONSITE: t.onsite }
  const locale = document.documentElement.lang
  const region = new Intl.DisplayNames(locale, { type: 'region' })
  function place(code?: string) {
    if (code === 'WORLDWIDE') return t.worldwide
    if (!code || !/^[A-Z]{2}$/.test(code)) return code
    return region.of(code) ?? code
  }
  const loc = 'locations' in job ? job.locations?.[0] : null
  const where =
    'country' in job
      ? place(job.country)
      : [loc?.addressLocality, place(loc?.addressCountry) ?? loc?.addressRegion].filter(Boolean).join(', ')
  const workplace = job.workplaceType && types[job.workplaceType]
  const remote = job.workplaceType === 'REMOTE'
  const applicants = job.applicantLocations ?? []
  const showEligibility = detail && applicants.length > 0 && (!remote || !!where || applicants.length > 2)
  const eligible = applicants.slice(0, 2).map(place).join(', ')
  return (
    <JobFacts
      pay={formatPay(job.salary, locale, t)}
      remote={remote ? workplace : null}
      who={showEligibility ? t.eligible + ' · ' + applicants.map(place).join(', ') : null}
      where={remote ? where || (showEligibility ? null : eligible) : [workplace, where].filter(Boolean).join(', ')}
    />
  )
}
export function JobFilters({ args }: { args: Partial<ListJobsQuery> }) {
  const { t, open } = useApp()
  function search(filter: 'personal' | 'remote') {
    const query = { ...args }
    delete query.cursor
    if (filter === 'personal') {
      if (query.sort === 'forYou') delete query.sort
      else query.sort = 'forYou'
    }
    if (filter === 'remote') {
      if (query.workplaceType?.join() === 'REMOTE') delete query.workplaceType
      else query.workplaceType = ['REMOTE']
    }
    open('search_jobs', query, 'filter')
  }
  return (
    <div className="flex flex-wrap gap-1.5">
      {(
        [
          ['personal', t.forYou, UserRound, args.sort === 'forYou'],
          ['remote', t.remote, Monitor, args.workplaceType?.join() === 'REMOTE'],
        ] as const
      ).map(([name, label, Icon, checked]) => (
        <button
          key={name}
          type="button"
          aria-pressed={checked}
          onClick={() => search(name)}
          className="flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border bg-background px-2.5 text-[13px] font-medium aria-pressed:border-brand/20 aria-pressed:bg-brand-soft aria-pressed:text-brand-strong focus-visible:ring-2"
        >
          <Icon size={14} />
          {label}
        </button>
      ))}
    </div>
  )
}
export function Jobs({ data }: { data: Results }) {
  const { t, link } = useApp()
  const pro = data.earlyAccess?.proUrl
  const rows = data.items.map((job, i) => <Card key={job.id} job={job} recommended={i < (data.profileMatches ?? 0)} />)
  for (const preview of [...(data.earlyAccess?.previews ?? [])].sort((a, b) => a.position - b.position)) {
    rows.splice(
      preview.position,
      0,
      <Listing key={'lock' + preview.position} employer={null}>
        {/* A locked job is a real job with few details; it opens the Pro page, never a job page. */}
        <button
          type="button"
          disabled={!pro}
          onClick={() => pro && link(pro)}
          className="text-left font-medium leading-snug outline-none after:absolute after:inset-0 after:content-[''] enabled:cursor-pointer focus-visible:underline"
        >
          {preview.title || t.job}
        </button>
        <div className="mt-1 flex items-center gap-2 text-[13px] font-medium text-brand-strong">
          <span aria-hidden="true" className="h-2 w-14 rounded-sm bg-muted-foreground/40 blur-[3px]" />
          {t.locked} · Pro
        </div>
        <Facts job={preview} />
      </Listing>,
    )
  }
  return rows.length ? <ul className="divide-y divide-border/70 bg-card">{rows}</ul> : <Empty />
}
function Card({ job, recommended }: { job: JobSummary; recommended: boolean }) {
  const { t, open, selected, toggle, queued } = useApp()
  const chosen = selected.has(job.id)
  const done = queued.has(job.id)
  return (
    <Listing
      employer={{ name: job.employer.name, logoUrl: null }}
      className="gap-2.5 px-3 py-3.5 has-checked:bg-brand-wash min-[460px]:gap-3.5 min-[460px]:px-4 min-[460px]:py-4"
      action={
        done ? (
          <Check aria-label={t.queued} className="size-5 text-success" />
        ) : (
          <label className="relative z-10 -m-1.5 grid size-8 cursor-pointer place-items-center">
            <input
              className="peer size-[18px] appearance-none rounded-[5px] border border-input bg-background checked:border-brand checked:bg-brand focus-visible:ring-2 disabled:opacity-40"
              type="checkbox"
              aria-label={join([job.title, job.employer.name])}
              checked={chosen}
              disabled={!chosen && selected.size >= 20}
              onChange={() => toggle(job)}
            />
            <Check
              aria-hidden
              className="pointer-events-none absolute hidden size-3.5 text-white peer-checked:block"
              strokeWidth={3}
            />
          </label>
        )
      }
    >
      <button
        className="text-left text-[15px] leading-snug font-semibold after:absolute after:inset-0 focus-visible:underline min-[460px]:text-base min-[460px]:font-medium"
        onClick={() => open('get_job', { jobId: job.id })}
      >
        {job.title}
      </button>
      <p className="mt-0.5 truncate text-sm text-muted-foreground">{job.employer.name}</p>
      <Facts job={job} />
      {(recommended || done) && (
        <p className="mt-2 flex flex-wrap items-center gap-1.5 text-[13px] text-brand-strong">
          {recommended && (
            <>
              <Check size={14} />
              <span>{t.recommended}</span>
            </>
          )}
          {done && <span className="font-medium text-success">{t.queued}</span>}
        </p>
      )}
    </Listing>
  )
}
export function Job({ job }: { job: JobDetail }) {
  const { t, open } = useApp()
  const args = { jobId: job.id }
  return (
    <article className="space-y-3 p-4">
      <div className="flex gap-3">
        <CompanyLogo name={job.employer.name} url={null} />
        <div>
          <h3 className="text-xl font-semibold tracking-tight">{job.title}</h3>
          <p className="text-muted-foreground">{job.employer.name}</p>
          <Facts job={job} detail />
        </div>
      </div>
      {job.status === 'closed' ? (
        <p className="text-destructive">{t.closed}</p>
      ) : (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <QueueButton id={job.id} />
          <Button onClick={() => open('get_application_form', args)}>{t.prepare}</Button>
          <div className="flex flex-wrap items-center gap-3 text-[13px] font-medium text-brand-strong">
            <button
              className="min-h-8 hover:underline"
              onClick={() => open('rate_job_fit', { ...args, depth: 'full' })}
            >
              {t.fit}
              <span className="sr-only"> · Pro</span>
            </button>
            <button className="min-h-8 hover:underline" onClick={() => open('tailor_cv', args)}>
              {t.tailor}
              <span className="sr-only"> · Pro</span>
            </button>
            <span aria-hidden className="rounded-md bg-brand-soft px-1.5 py-0.5 text-xs">
              Pro
            </span>
          </div>
        </div>
      )}
      {!!job.skills?.length && (
        <div className="flex flex-wrap gap-1">
          {job.skills.map((skill) => (
            <span key={skill} className="rounded-md bg-muted px-2 py-1 text-xs">
              {skill}
            </span>
          ))}
        </div>
      )}
      <External url={job.url} label={t.posting} />
      <p className="border-t pt-3 leading-relaxed whitespace-pre-line">{job.description}</p>
    </article>
  )
}
export function Saved({ items }: { items: SavedJob[] }) {
  const { t, open } = useApp()
  return items.length ? (
    <div className="divide-y">
      {items.map((job) => (
        <div key={job.id} className="relative flex items-center gap-3 px-4 py-3 has-[button:hover]:bg-muted">
          <CompanyLogo name={job.company || job.title || ''} url={null} className="size-8" />
          <div className="min-w-0 flex-1">
            {job.jobId ? (
              <button
                className="text-left font-semibold after:absolute after:inset-0 focus-visible:underline"
                onClick={() => open('get_job', { jobId: job.jobId })}
              >
                {job.title || t.job}
              </button>
            ) : (
              <span className="font-semibold">{job.title}</span>
            )}
            <p className="text-xs text-muted-foreground">
              {join([job.company, job.status === 'dismissed' ? t.dismiss : null])}
            </p>
          </div>
          {job.jobId ? (
            <ChevronRight className="shrink-0 text-muted-foreground" size={16} />
          ) : (
            <External url={job.url} label={t.posting} />
          )}
        </div>
      ))}
    </div>
  ) : (
    <Empty />
  )
}
export function Fit({ fit, fromJob }: { fit: JobFit; fromJob: boolean }) {
  const { open, t } = useApp()
  if (fit.status === 'rating') return <Progress tool="get_job_fit" id={fit.id} />
  if (fit.status !== 'done')
    return (
      <p role="alert" className="p-4 text-destructive">
        {t.failed} · {fit.failure}
      </p>
    )
  return (
    <section className="space-y-4 p-4">
      <div className="flex items-start gap-4">
        <div className={fit.score <= 5 ? 'shrink-0 text-warning' : 'shrink-0 text-success'}>
          <p className="flex items-baseline tabular-nums">
            <span className="text-4xl leading-none font-semibold tracking-tight">{fit.score}</span>
            <span className="text-base font-medium opacity-60">/10</span>
          </p>
        </div>
        <p className="text-balance">{fit.verdict}</p>
      </div>
      <div className="grid gap-3 empty:hidden min-[480px]:grid-cols-2">
        {(
          [
            ['strengths', t.strengths],
            ['gaps', t.gaps],
          ] as const
        )
          .filter(([key]) => fit[key]?.length)
          .map(([key, title]) => (
            <div key={key} className="rounded-xl bg-muted p-3 only:col-span-full">
              <h3 className="font-semibold">{title}</h3>
              <ul className="mt-1 list-disc space-y-1 pl-4">
                {fit[key]?.map((s, i) => (
                  <li key={i}>{s}</li>
                ))}
              </ul>
            </div>
          ))}
      </div>
      {fit.requirements?.map((r, i) => (
        <details key={i} className="border-t pt-2">
          <summary>
            <strong>{r.score}/5</strong> · {r.requirement}
            {r.mustHave ? ' · ' + t.required : ''}
          </summary>
          <p className="my-2">{r.commentary}</p>
          {r.evidence?.map((s, j) => (
            <blockquote key={j} className="border-l-2 pl-3 text-muted-foreground">
              {s}
            </blockquote>
          ))}
        </details>
      ))}
      {fit.jobId && (
        <div className="flex flex-wrap gap-2">
          {!fromJob && <Button onClick={() => open('get_job', { jobId: fit.jobId })}>{t.job}</Button>}
          <QueueButton id={fit.jobId} />
        </div>
      )}
    </section>
  )
}
