/**
 * /jobs/{id}-{slug}: one job (handlers/jobpages Show), signed in or not. What it pays and where, the posting itself,
 * the company behind it, and links to the job page. Applying happens in the extension: it opens the page and
 * fills the form, and the person checks it and presses submit. Closed jobs stay readable. A guest gets no
 * links to the posting and no Save: a banner asks them to sign in to apply with LazyHundred. "How well do I
 * fit?" (FitCard) compares an open job with the person's profile; the report requires Pro.
 */
import { Link } from '@inertiajs/react'
import { cvReady, normalizeProfile } from '@lazyhundred/shared/profile'
import { ArrowLeftIcon, ArrowRightIcon, ExternalLinkIcon, GlobeIcon, FileTextIcon, SendIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { ShellCrumbs } from '@/components/app/shell-slots'
import { useJobFormat } from '@/components/jobs/format'
import { JobBanner } from '@/components/jobs/job-banner'
import { FitCard } from '@/components/jobs/fit-card'
import { CompanyLogo, JobBadges, SaveButton } from '@/components/jobs/job-parts'
import { Badge } from '@/components/ui/badge'
import { buttonVariants } from '@/components/ui/button'
import { useT } from '@/i18n'
import { cn } from '@/lib/cn'
import { backToList } from '@/lib/job-navigation'
import { hasProAccess, pageHref, useMaybeMe } from '@/lib/me'
import type { SavedProfile } from '@/types/account'
import type { CompanyProfile, JobDetail, JobFit } from '@/types/jobs'

/**
 * `fit` is the signed-in person's current fit for the job (null: not checked yet) and `fitRun` a rating under way
 * or failed since; a guest has neither.
 */
export default function JobPage({
  job,
  fit,
  fitRun,
  profile,
}: {
  job: JobDetail
  fit?: JobFit | null
  fitRun?: JobFit | null
  profile?: SavedProfile | null
}) {
  return (
    <>
      <ShellCrumbs crumbs={[{ label: job.title }]} />
      <BackLink />
      <Job job={job} fit={fit} fitRun={fitRun} profile={profile} />
    </>
  )
}

/** Back to the list as it was (filters and scroll) when we came from it; else to the list. */
function BackLink() {
  const t = useT().jobs
  const className = cn(buttonVariants({ variant: 'ghost', size: 'sm' }), '-ml-2 mb-4 text-muted-foreground')
  return (
    <Link href={pageHref('/jobs')} onBefore={backToList} className={className}>
      <ArrowLeftIcon />
      {t.back}
    </Link>
  )
}

function Job({
  job,
  fit,
  fitRun,
  profile,
}: {
  job: JobDetail
  fit?: JobFit | null
  fitRun?: JobFit | null
  profile?: SavedProfile | null
}) {
  const t = useT().jobs
  const proLabel = useT().settings.plans.pro
  const f = useJobFormat()
  const closed = job.status === 'closed'
  const pay = f.salary(job.salary)
  const kind =
    job.employer.kind === 'agency' || job.employer.kind === 'staffing' || job.employer.kind === 'marketplace'
      ? t[job.employer.kind]
      : null
  const places = job.locations.map(f.place).filter(Boolean)
  // "German (required), Dutch (nice to have)"
  const spoken = [
    ...job.requiredLanguages.map((l) => t.languageRequired(f.languageName(l))),
    ...job.preferredLanguages.map((l) => t.languageNice(f.languageName(l))),
  ]
  const facts = [
    f.workplace(job.workplaceType),
    ...job.employmentType.map((e) => t.types[e]),
    job.seniority && t.seniorities[job.seniority],
    job.category && t.categories[job.category],
  ].filter((x): x is string => !!x)
  const me = useMaybeMe()
  const guest = !me
  const pro = hasProAccess(me)
  const ready = !!profile && cvReady(normalizeProfile(profile.data))
  // A guest has the banner below instead: they apply by signing in first.
  const actions = guest ? null : (
    <>
      <SaveButton job={job} label labelClassName="sr-only sm:not-sr-only" />
      <a
        href={job.url}
        target="_blank"
        rel="noopener noreferrer"
        className={buttonVariants({ variant: closed ? 'outline' : 'default' })}
      >
        {t.openJobPage}
        <ExternalLinkIcon />
      </a>
    </>
  )

  return (
    <article className="space-y-8 pb-16 sm:pb-0">
      <header className="flex flex-col gap-5 sm:flex-row sm:items-start">
        <CompanyLogo name={job.employer.name} url={job.employer.logoUrl} className="size-14 rounded-xl" />
        <div className="min-w-0 flex-1 space-y-2">
          <h1 className="text-2xl font-semibold tracking-tight text-balance">{job.title}</h1>
          <p className="text-muted-foreground">
            {job.employer.name}
            {kind && ` (${kind})`}
            {job.hiringFor && <span>{` · ${t.hiringFor(job.hiringFor)}`}</span>}
          </p>
          <div className="flex flex-wrap items-center gap-1.5 pt-1">
            {pay && <Badge className="border-transparent bg-success-soft text-success">{pay}</Badge>}
            {facts.map((x) => (
              <Badge key={x} variant="outline">
                {x}
              </Badge>
            ))}
            <JobBadges job={job} closed={closed} />
          </div>
        </div>
        {/* On phones the actions sit in a bar above the bottom menu instead, always in reach. */}
        <div className="hidden shrink-0 flex-wrap gap-2 sm:flex">{actions}</div>
      </header>
      {actions && (
        <div className="fixed inset-x-0 bottom-[calc(4rem+env(safe-area-inset-bottom))] z-30 flex gap-2 border-t bg-background/95 px-4 py-3 backdrop-blur sm:hidden [&>a]:flex-1">
          {actions}
        </div>
      )}

      <div className="@container space-y-4">
        {closed ? (
          <p className="rounded-lg border border-destructive/20 bg-destructive/5 px-4 py-3 text-sm text-destructive">
            {t.closedNote}
          </p>
        ) : guest ? (
          <JobBanner title={t.guestApplyTitle} icon={SendIcon} action={t.guestApply}>
            {t.guestApplyBody}
          </JobBanner>
        ) : (
          <JobBanner
            icon={FileTextIcon}
            button={
              <Link
                href={pageHref(pro && !ready ? '/profile' : pro ? `/cvs/new?tailor=${job.id}` : '/pro')}
                className={buttonVariants({ variant: pro && !ready ? 'outline' : 'default' })}
              >
                {pro && !ready ? t.completeProfile : t.tailorCv}
                {!pro && ` · ${proLabel}`}
              </Link>
            }
          >
            {pro && !ready ? t.tailorNeedsProfile : t.tailorBody}
          </JobBanner>
        )}

        {!closed && <FitCard jobId={job.id} fit={fit} run={fitRun} profile={profile} />}
      </div>

      <div className="grid gap-10 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <section aria-labelledby="about-job" className="min-w-0">
          <h2 id="about-job" className="mb-4 text-base font-semibold">
            {t.about}
          </h2>
          <Description text={job.description} />
          {job.skills.length > 0 && (
            <div className="mt-8 space-y-3">
              <h3 className="text-sm font-semibold">{t.skillsTitle}</h3>
              <div className="flex flex-wrap gap-1.5">
                {job.skills.map((s) => (
                  <Badge key={s} variant="secondary">
                    {s}
                  </Badge>
                ))}
              </div>
            </div>
          )}
        </section>

        <aside className="space-y-6">
          <Facts title={t.detailsTitle}>
            <Fact label={t.whoCanApplyTitle}>
              {job.applicantLocations.length ? job.applicantLocations.map(f.applicantPlace).join(', ') : t.whoUnknown}
            </Fact>
            {places.length > 0 && <Fact label={t.whereTitle}>{places.join('; ')}</Fact>}
            {pay && <Fact label={t.payTitle}>{pay}</Fact>}
            {job.workHours && <Fact label={t.hours}>{job.workHours}</Fact>}
            {job.department && <Fact label={t.department}>{job.department}</Fact>}
            {spoken.length > 0 && <Fact label={t.spokenLanguagesLabel}>{spoken.join(', ')}</Fact>}
            {job.language && <Fact label={t.languageLabel}>{f.languageName(job.language)}</Fact>}
            <Fact label={t.postedOn}>{f.date(job.datePosted ?? job.firstSeenAt)}</Fact>
            {job.validThrough && <Fact label={t.applyBy}>{f.date(job.validThrough)}</Fact>}
          </Facts>
          {job.company && <Company company={job.company} />}
        </aside>
      </div>
    </article>
  )
}

function Facts({ title, children }: { title: ReactNode; children: ReactNode }) {
  return (
    <section className="rounded-2xl border bg-card p-5">
      <h2 className="mb-4 text-sm font-semibold">{title}</h2>
      <dl className="space-y-3 text-sm">{children}</dl>
    </section>
  )
}

function Fact({ label, children }: { label: ReactNode; children: ReactNode }) {
  return (
    <div className="space-y-0.5">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="leading-snug">{children}</dd>
    </div>
  )
}

/** Brand names, the same in every language. */
const SITE_NAMES: Record<keyof CompanyProfile['links'], string> = {
  linkedin: 'LinkedIn',
  x: 'X',
  facebook: 'Facebook',
  instagram: 'Instagram',
  youtube: 'YouTube',
  tiktok: 'TikTok',
  github: 'GitHub',
  glassdoor: 'Glassdoor',
  crunchbase: 'Crunchbase',
}

function Company({ company: c }: { company: CompanyProfile }) {
  const t = useT().jobs
  const f = useJobFormat()
  const based = [c.city, c.country && f.regionName(c.country)].filter(Boolean).join(', ')
  const size = c.employeeCount
    ? t.company.people(f.number(c.employeeCount))
    : c.size
      ? c.size.estimated
        ? t.company.sizeEstimated(c.size.band)
        : t.company.people(c.size.band)
      : null
  const pay =
    c.hiring.pay &&
    f.salary({ currency: c.hiring.pay.currency, unit: c.hiring.pay.unit, min: c.hiring.pay.min, max: c.hiring.pay.max })
  const links = Object.entries(c.links).filter(
    (e): e is [keyof typeof SITE_NAMES, string] => !!e[1] && e[0] in SITE_NAMES,
  )
  return (
    <section className="rounded-2xl border bg-card p-5" aria-labelledby="about-company">
      <div className="mb-4 flex items-center gap-3">
        <CompanyLogo name={c.name} url={c.logoUrl} />
        <div className="min-w-0">
          <h2 id="about-company" className="truncate text-sm font-semibold">
            {c.name}
          </h2>
          {c.website && (
            <a
              href={`https://${c.website}`}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground"
            >
              <GlobeIcon className="size-3" aria-hidden="true" />
              {c.website}
            </a>
          )}
        </div>
      </div>
      {c.description && <p className="mb-4 text-sm leading-relaxed text-muted-foreground">{c.description}</p>}
      <dl className="grid grid-cols-2 gap-x-4 gap-y-3 text-sm">
        {based && <Fact label={t.company.based}>{based}</Fact>}
        {size && <Fact label={t.company.size}>{size}</Fact>}
        {c.foundedYear && <Fact label={t.company.founded}>{c.foundedYear}</Fact>}
        <Fact label={t.company.openJobs}>{f.number(c.hiring.openJobs)}</Fact>
        <Fact label={t.company.newJobs}>{f.number(c.hiring.newLast30Days)}</Fact>
        {c.hiring.remotePercent !== null && (
          <Fact label={t.company.remote}>{t.company.remoteShare(c.hiring.remotePercent)}</Fact>
        )}
        {pay && (
          <div className="col-span-2">
            <Fact label={t.company.typicalPay}>{pay}</Fact>
          </div>
        )}
      </dl>
      {c.hiring.openJobs > 0 && (
        // The board narrowed to this employer (a guest sees its first 60 jobs, as any search).
        <Link
          href={`${pageHref('/jobs')}?${new URLSearchParams({ employer: c.id }).toString()}`}
          className="mt-4 inline-flex items-center gap-1 text-sm font-medium text-brand-strong hover:underline"
        >
          {t.company.seeAllJobs(c.name)}
          <ArrowRightIcon className="size-3.5" aria-hidden="true" />
        </Link>
      )}
      {links.length > 0 && (
        <div className="mt-4 flex flex-wrap gap-x-3 gap-y-1 border-t pt-4 text-sm">
          {links.map(([site, url]) => (
            <a
              key={site}
              href={url}
              target="_blank"
              rel="noopener noreferrer"
              className="text-brand-strong underline-offset-4 hover:underline"
            >
              {SITE_NAMES[site]}
            </a>
          ))}
        </div>
      )}
    </section>
  )
}

/** The crawler's clean text: "## " headings, "- " bullets, blank lines between paragraphs. */
function Description({ text }: { text: string }) {
  const blocks = text.split(/\n{2,}/)
  return (
    <div className="max-w-[70ch] space-y-3.5 text-[0.9375rem] leading-relaxed">
      {blocks.map((block, i) => {
        const lines = block.split('\n').filter((l) => l.trim())
        if (!lines.length) return null
        if (lines.every((l) => l.startsWith('- ')))
          return (
            <ul key={i} className="list-disc space-y-1.5 pl-5 marker:text-muted-foreground">
              {lines.map((l, j) => (
                <li key={j}>{l.slice(2)}</li>
              ))}
            </ul>
          )
        return (
          <div key={i} className="space-y-1.5">
            {lines.map((l, j) =>
              l.startsWith('## ') ? (
                <h3 key={j} className="pt-2 font-semibold">
                  {l.slice(3)}
                </h3>
              ) : l.startsWith('- ') ? (
                <p key={j} className="pl-4 -indent-3">
                  • {l.slice(2)}
                </p>
              ) : (
                <p key={j}>{l}</p>
              ),
            )}
          </div>
        )
      })}
    </div>
  )
}
