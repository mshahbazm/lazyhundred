/**
 * "How well do I fit?" on a job's page (handlers/jobfitchecks, package fit): our AI compares the job with the
 * person's profile, honestly. A quick check gives the score, a verdict, what they bring and what's missing;
 * "Rate each requirement" adds every requirement rated against the profile. The fit is stored on the account,
 * so the extension shows the same one, and the page carries it (the `fit` prop) until the profile or the job
 * changes. Our AI rates on the queue: the page carries a rating under way or failed since as `run`, and reloads
 * both while it is rating. Guests and Free users see what a Pro fit report includes.
 */
import { Link, router } from '@inertiajs/react'
import { GaugeIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { Mascot } from '@/components/app/logo'
import { Button } from '@/components/ui/button'
import { useT } from '@/i18n'
import { errorText } from '@/lib/errors'
import { cn } from '@/lib/cn'
import { hasProAccess, pageHref, useMaybeMe } from '@/lib/me'
import { useReloadWhile } from '@/lib/reload'
import fitAnimation from './art/profile-fit.gif'
import fitStill from './art/profile-fit.png'
import type { FitDepth, FitRequirement, JobFit } from '@/types/jobs'

type Band = 'longShot' | 'borderline' | 'worthAShot' | 'goodFit' | 'strongFit'

/** The score as a word: the extension's bands (packages/extension/src/lib/fitBands.ts). */
function bandOf(score: number): Band {
  if (score <= 4) return 'longShot'
  if (score === 5) return 'borderline'
  if (score === 6) return 'worthAShot'
  if (score <= 8) return 'goodFit'
  return 'strongFit'
}

/** `fit` is the current done fit, `run` a rating under way or failed since; both null when there is none. */
export function FitCard({ jobId, fit, run }: { jobId: string; fit?: JobFit | null; run?: JobFit | null }) {
  const t = useT()
  const f = t.jobs.fit
  const pro = hasProAccess(useMaybeMe())
  const [posting, setPosting] = useState<FitDepth | null>(null)
  const [error, setError] = useState<string>()
  const rating = run?.status === 'rating' ? run.depth : null
  const { slow } = useReloadWhile(rating !== null, ['fit', 'fitRun'])

  const check = (depth: FitDepth) => {
    setPosting(depth)
    setError(undefined)
    router.post(
      pageHref(`/jobs/${jobId}/fit`),
      { depth },
      {
        preserveScroll: true,
        preserveState: true,
        only: ['fit', 'fitRun'],
        onError: (errors) => setError(Object.values(errors)[0] ?? 'generic'),
        onHttpException: () => setError('generic'),
        onNetworkError: () => setError('OFFLINE'),
        onFinish: () => setPosting(null),
      },
    )
  }

  const working = posting ?? rating
  const progress = working && (
    <p className="flex items-center gap-3 text-sm text-muted-foreground" aria-live="polite">
      {fit?.status === 'done' && <Mascot mood={slow ? 'sleepy' : 'thinking'} className="size-8" />}
      {slow ? f.slow : working === 'full' ? f.checkingFull : f.checking}
    </p>
  )
  const code = error ?? (run?.status === 'failed' ? (run.failure ?? 'AI_FAILED') : undefined)
  const failure = !working && code && (
    <p role="alert" className="text-sm text-destructive">
      {errorText(t, code)}{' '}
      {code === 'NO_WORK_HISTORY' && (
        <Link href={pageHref('/profile')} className="font-medium underline underline-offset-4">
          {f.addWork}
        </Link>
      )}
    </p>
  )

  if (!pro || fit?.status !== 'done')
    return (
      <section
        aria-labelledby="job-fit"
        className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1 rounded-2xl border border-brand/15 bg-brand-wash p-5 @xl:px-6"
      >
        <h2 id="job-fit" className="text-lg font-semibold tracking-tight">
          {f.title}
        </h2>
        <div className="col-start-2 row-start-1 grid size-10 place-items-center @xl:row-span-2 @xl:mr-4 @xl:size-16 @3xl:mr-7 @3xl:size-18">
          {working ? (
            <Mascot mood={slow ? 'sleepy' : 'thinking'} className="size-8 @xl:size-12" />
          ) : (
            <picture>
              <source media="(prefers-reduced-motion: reduce)" srcSet={fitStill} />
              <img src={fitAnimation} width="72" height="72" alt="" className="w-full" />
            </picture>
          )}
        </div>
        <div className="col-span-2 space-y-3 @xl:col-span-1">
          <p className="max-w-xl text-sm leading-relaxed text-foreground/75">{pro ? f.intro : f.guestBody}</p>
          {!pro ? (
            <Link href={pageHref('/pro')} className="font-medium text-brand-strong hover:underline">
              {t.nav.support}
            </Link>
          ) : (
            <>
              {progress || (
                <Button variant="brand" size="lg" className="px-4" onClick={() => check('quick')}>
                  {f.check}
                </Button>
              )}
              {failure}
            </>
          )}
        </div>
      </section>
    )

  const band = bandOf(fit.score)
  const low = band === 'longShot' || band === 'borderline'
  return (
    <Card>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:gap-5">
        <div className={cn('shrink-0', low ? 'text-warning' : 'text-success')}>
          <p className="flex items-baseline tabular-nums">
            <span className="text-4xl leading-none font-semibold tracking-tight">{fit.score}</span>
            <span className="text-base font-medium opacity-60">{f.outOf}</span>
          </p>
          <p className="mt-1 text-xs font-semibold tracking-wide uppercase">{f.bands[band]}</p>
        </div>
        <p className="text-sm text-balance">{fit.verdict}</p>
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <Points title={f.strengths} items={fit.strengths} />
        <Points title={f.gaps} items={fit.gaps} />
      </div>
      {fit.depth === 'full' ? (
        <Requirements items={fit.requirements} />
      ) : (
        progress || (
          <Button variant="outline" className="self-start" onClick={() => check('full')}>
            {f.full}
          </Button>
        )
      )}
      {failure}
      <p className="text-xs text-muted-foreground">{f.note}</p>
    </Card>
  )
}

function Card({ children }: { children: ReactNode }) {
  const t = useT().jobs.fit
  return (
    <section aria-labelledby="job-fit" className="flex flex-col gap-4 rounded-2xl border bg-card p-5 sm:p-6">
      <h2 id="job-fit" className="flex items-center gap-2 text-base font-semibold">
        <GaugeIcon className="size-4 text-brand" aria-hidden="true" />
        {t.title}
      </h2>
      {children}
    </section>
  )
}

function Points({ title, items }: { title: string; items: string[] }) {
  if (items.length === 0) return null
  return (
    <div className="space-y-1.5">
      <h3 className="text-sm font-medium">{title}</h3>
      <ul className="list-disc space-y-1 pl-5 text-sm text-muted-foreground">
        {items.map((x) => (
          <li key={x}>{x}</li>
        ))}
      </ul>
    </div>
  )
}

function Requirements({ items }: { items: FitRequirement[] }) {
  const f = useT().jobs.fit
  if (items.length === 0) return null
  return (
    <div className="space-y-2">
      <h3 className="text-sm font-medium">{f.requirements}</h3>
      <ul className="divide-y rounded-lg border">
        {items.map((r, i) => (
          <li key={i} className="flex items-start gap-3 px-3 py-2.5">
            <span
              className={cn(
                'mt-0.5 grid size-6 shrink-0 place-items-center rounded-md text-xs font-semibold tabular-nums',
                r.score >= 4
                  ? 'bg-success-soft text-success'
                  : r.score >= 3
                    ? 'bg-brand-soft text-brand-strong'
                    : 'bg-warning-soft text-warning',
              )}
              aria-label={f.scoreOf(r.score)}
            >
              {r.score}
            </span>
            <div className="min-w-0 flex-1 space-y-0.5">
              <p className="text-sm font-medium">
                {r.requirement}
                {r.mustHave && <span className="ml-2 text-xs font-normal text-muted-foreground">{f.mustHave}</span>}
              </p>
              {!r.notShown && r.commentary && <p className="text-sm text-muted-foreground">{r.commentary}</p>}
            </div>
            <span
              className={cn(
                'mt-0.5 shrink-0 text-xs font-medium',
                r.notShown || r.relevance === 'unrelated'
                  ? 'text-warning'
                  : r.relevance === 'direct'
                    ? 'text-success'
                    : 'text-brand-strong',
              )}
            >
              {r.notShown ? f.notShown : f.relevance[r.relevance]}
            </span>
          </li>
        ))}
      </ul>
    </div>
  )
}
