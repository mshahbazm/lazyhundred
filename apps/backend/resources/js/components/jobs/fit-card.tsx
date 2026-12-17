/**
 * "How well do I fit?" on a job's page (handlers/jobfitchecks, package fit): our AI compares the job with the
 * person's profile, honestly. A quick check gives the score, a verdict, what they bring and what's missing;
 * "Rate each requirement" adds every requirement rated against the profile. The fit is stored on the account,
 * so the extension shows the same one, and the page carries it (the `fit` prop) until the profile or the job
 * changes. Our AI rates on the queue: the page carries a rating under way or failed since as `run`, and reloads
 * both while it is rating. Guests and Free users see what a Pro fit report includes.
 */
import { Link, router } from '@inertiajs/react'
import { fitBand, fitSteps } from '../../../../../../packages/shared/src/fit'
import { normalizeProfile } from '@lazyhundred/shared/profile'
import { useState } from 'react'
import { Mascot } from '@/components/app/logo'
import { AddGap, type WorkChoice } from '@/components/jobs/add-gap'
import { Button } from '@/components/ui/button'
import { useT } from '@/i18n'
import { errorText } from '@/lib/errors'
import { hasProAccess, pageHref, useMaybeMe } from '@/lib/me'
import { useReloadWhile } from '@/lib/reload'
import fitAnimation from './art/profile-fit.gif'
import fitStill from './art/profile-fit.png'
import type { FitDepth, FitRequirement, JobFit } from '@/types/jobs'
import type { SavedProfile } from '@/types/account'

/** `fit` is the current done fit, `run` a rating under way or failed since; both null when there is none. */
export function FitCard({
  jobId,
  fit,
  run,
  profile,
}: {
  jobId: string
  fit?: JobFit | null
  run?: JobFit | null
  profile?: SavedProfile | null
}) {
  const t = useT()
  const f = t.jobs.fit
  const pro = hasProAccess(useMaybeMe())
  const [posting, setPosting] = useState<FitDepth | null>(null)
  const [error, setError] = useState<string>()
  const [changed, setChanged] = useState(false)
  const work: WorkChoice[] = profile
    ? normalizeProfile(profile.data).work.map((w) => ({ id: w.id, title: w.title, company: w.company }))
    : []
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

  return (
    <section
      aria-labelledby="job-fit"
      className="flex flex-col gap-5 rounded-2xl border bg-card p-5 font-fit text-fit-ink wrap-anywhere @xl:p-6"
    >
      <h2 id="job-fit" className="text-center text-lg font-semibold tracking-tight @xl:text-left">
        {f.title}
      </h2>
      <div className="grid items-center gap-4 @xl:grid-cols-[10.5rem_minmax(0,1fr)] @xl:gap-8">
        <div className="text-center" role="status">
          <p className="text-[4.5rem] leading-none font-medium tracking-[-0.065em]">
            {fit.score}
            <span className="text-[0.46em] font-normal tracking-[-0.055em] text-fit-body">{f.outOf}</span>
          </p>
          <div aria-hidden="true" className="mx-auto mt-2 mb-2.5 flex w-32 gap-0.5">
            {fitSteps.map((step) => (
              <span key={step} className={`h-1 flex-1 rounded-xs ${step <= fit.score ? 'bg-brand' : 'bg-fit-track'}`} />
            ))}
          </div>
          <p className="text-lg leading-tight font-medium tracking-tight">{f.bands[fitBand(fit.score)]}</p>
        </div>
        <p className="text-[15px] leading-relaxed text-pretty @xl:border-l @xl:pl-7 @xl:text-base">{fit.verdict}</p>
      </div>
      {(fit.strengths.length > 0 || fit.gaps.length > 0) && (
        <div className="grid gap-5 border-t pt-5 @2xl:grid-flow-col @2xl:auto-cols-fr @2xl:gap-8">
          <Points title={f.strengths} items={fit.strengths} />
          <Points title={f.gaps} items={fit.gaps} add={{ jobId, work, onAdded: () => setChanged(true) }} />
        </div>
      )}
      {fit.depth === 'full' ? (
        <Requirements items={fit.requirements} add={{ jobId, work, onAdded: () => setChanged(true) }} />
      ) : (
        progress || (
          <Button
            variant="outline"
            className="h-auto min-h-9 max-w-full self-start whitespace-normal"
            onClick={() => check('full')}
          >
            {f.full}
          </Button>
        )
      )}
      {changed &&
        (progress || (
          <div className="flex flex-wrap items-center gap-3 rounded-xl bg-brand-wash p-3 text-sm">
            <p className="flex-1">{f.profileChanged}</p>
            <Button variant="brand" size="sm" onClick={() => check(fit.depth)}>
              {f.checkAgain}
            </Button>
          </div>
        ))}
      {failure}
      <p className="text-xs text-muted-foreground">{f.note}</p>
    </section>
  )
}

type AddProps = { jobId: string; work: WorkChoice[]; onAdded: () => void }

function Points({ title, items, add }: { title: string; items: string[]; add?: AddProps }) {
  if (!items.length) return null
  return (
    <div className="space-y-2">
      <h3 className="text-base font-semibold tracking-tight">{title}</h3>
      <ul className="list-disc space-y-2 pl-4 text-sm leading-relaxed text-fit-body marker:text-muted-foreground/60">
        {items.map((item, i) => (
          <li key={i}>
            {item}
            {add && <AddGap {...add} gap={item} />}
          </li>
        ))}
      </ul>
    </div>
  )
}

function Requirements({ items, add }: { items: FitRequirement[]; add: AddProps }) {
  const f = useT().jobs.fit
  if (!items.length) return null
  return (
    <div className="border-t pt-5">
      <h3 className="text-base font-semibold tracking-tight">{f.requirements}</h3>
      <ul className="divide-y">
        {items.map((r, i) => (
          <li key={i} className="flex items-start gap-4 py-4 last:pb-0">
            <span
              className="shrink-0 text-lg leading-tight font-medium tabular-nums"
              role="img"
              aria-label={f.scoreOf(r.score)}
            >
              {r.score}
              <span className="text-xs font-normal text-fit-body">/5</span>
            </span>
            <div className="min-w-0 flex-1 space-y-1">
              <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                <p className="text-sm font-semibold">
                  {r.requirement}
                  {r.mustHave && <span className="ml-2 text-xs font-normal text-fit-body">{f.mustHave}</span>}
                </p>
                <span className="text-xs font-medium text-fit-body">
                  {r.notShown ? f.notShown : f.relevance[r.relevance]}
                </span>
              </div>
              {!r.notShown && r.commentary && <p className="text-sm leading-relaxed text-fit-body">{r.commentary}</p>}
              {(r.notShown || r.score <= 2) && <AddGap {...add} gap={r.requirement} />}
            </div>
          </li>
        ))}
      </ul>
    </div>
  )
}
