/**
 * The profile wizard: a new person's first profile, in five short steps. Step 1 makes their account
 * (`AccountStep`, what a guest on /app/profile sees: the sign-in form, Google or LinkedIn, which brings
 * them back to /app/profile). Steps 2–5 (`GuidedStart`, for a signed-in person with an empty profile) run over
 * the same draft as the full editor: their CV, the work they want and where they live, how to reach them, and
 * their latest job. Finishing saves; skipping goes to the full profile with whatever was typed kept. The
 * country is a must (it decides which jobs they can apply to): it starts as our guess from the browser's time
 * zone, theirs to change. Nothing is saved, or shown in the editor, before there is an account.
 *
 * The CV step uploads a PDF as a CV (POST /app/cvs) or lets them fill it in themselves. With AI on the
 * server we read it into the profile while they go on (resumes/read.go adds what the CV says, never
 * replacing what they wrote); the page watches it (pages/Profile.tsx) and the steps after show what it
 * filled in, theirs to check and change before they save. Without AI it waits (`pending`) until the server
 * has AI, and the steps go on by hand.
 */
import { uid, type WorkEntry } from '@/types/profile'
import { usePage } from '@inertiajs/react'
import { ArrowRightIcon, BookmarkIcon, ListChecksIcon, ArrowLeftIcon, UploadIcon } from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { cvFileProblem, readingMood, useCvUpload } from '@/components/app/cv'
import { ProfileBenefits } from '@/components/app/profile-benefits'
import { Mascot } from '@/components/app/logo'
import { InlineError, Spinner } from '@/components/app/page'
import { SignInForm, type SignInProvider } from '@/components/app/sign-in-form'
import { Button } from '@/components/ui/button'
import { useT } from '@/i18n'
import { errorMessage } from '@/lib/actions'
import { cn } from '@/lib/cn'
import { guessedCountry } from '@/lib/places'
import { useMe } from '@/lib/me'
import type { ReadingStatus, UploadedResume } from '@/types/account'
import type { ProfileDraft } from './draft'
import { TextField } from './fields'
import { WorkBasics } from './history'
import { JobSearchFields } from './sections'

/** Every step of the wizard: making the account is the first. */
const STEPS = 5
/** GuidedStart's steps, after the account: the CV, then the work they want, how to reach them, their latest job. */
const CV = 2
const JOBS = 3
const ABOUT = 4
const WORK = 5

/** Step 1, for a guest: make the account (or sign in to the one they have), then come back here. */
export function AccountStep({ providers }: { providers: SignInProvider[] }) {
  const t = useT()
  const { flash } = usePage()
  const [started, setStarted] = useState(!!flash.error)
  if (!started) {
    const p = t.profile
    return (
      <section className="mx-auto max-w-xl pt-5 sm:pt-12 lg:pt-16">
        <h1 className="text-3xl leading-tight font-semibold tracking-tight text-balance sm:text-4xl">{p.introTitle}</h1>
        <p className="mt-3 mb-8 text-base leading-relaxed text-pretty text-muted-foreground">{p.introLead}</p>
        <ProfileBenefits />
        <div className="mt-6 mb-8 flex flex-wrap gap-x-6 gap-y-2 border-t pt-5 text-sm text-muted-foreground">
          <span className="inline-flex items-center gap-2">
            <BookmarkIcon className="size-4" aria-hidden="true" />
            {p.introSave}
          </span>
          <span className="inline-flex items-center gap-2">
            <ListChecksIcon className="size-4" aria-hidden="true" />
            {p.introTrack}
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <Button variant="brand" size="lg" className="h-11 px-5" onClick={() => setStarted(true)}>
            {p.introStart}
            <ArrowRightIcon aria-hidden="true" />
          </Button>
          <Button variant="ghost" size="lg" className="h-11 text-brand-strong" onClick={() => setStarted(true)}>
            {t.nav.signIn}
          </Button>
        </div>
      </section>
    )
  }
  return (
    <WizardFrame step={1} intro>
      <Button variant="ghost" size="sm" className="text-muted-foreground" onClick={() => setStarted(false)}>
        <ArrowLeftIcon aria-hidden="true" />
        {t.profile.startBack}
      </Button>
      {/* The first step opens the wizard: it carries the wizard's own heading, the form sits under it. */}
      <div className="mx-auto max-w-md text-center">
        <SignInForm
          providers={providers}
          to="/app/profile"
          note={t.profile.startAccountNote}
          heading={<WizardHeading center title={t.profile.startTitle} body={t.profile.startBody} />}
        />
      </div>
    </WizardFrame>
  )
}

/** The wizard around a step: its name, the step counter and the bar, and the line about it at the foot. */
function WizardFrame({ step, intro, children }: { step: number; intro?: boolean; children: ReactNode }) {
  const t = useT().profile
  return (
    <div className="mx-auto flex min-h-[calc(100svh-7rem)] max-w-2xl flex-col">
      <div className="flex-1 pt-2 sm:pt-8">
        {children}
        {!intro && <p className="mt-10 border-t pt-5 text-sm text-muted-foreground">{t.startBody}</p>}
      </div>
      {/* Pinned to the bottom of the panel: where they are, out of the way of the step itself. */}
      <div className="sticky bottom-0 bg-background pt-3 pb-5">
        <div className="mb-2 flex items-baseline justify-between gap-3 text-sm">
          <span className="font-medium">{intro ? '' : t.startTitle}</span>
          <span className="text-muted-foreground tabular-nums">{t.startStep(step, STEPS)}</span>
        </div>
        <div
          className="h-1.5 overflow-hidden rounded-full bg-tint"
          role="progressbar"
          aria-valuemin={1}
          aria-valuemax={STEPS}
          aria-valuenow={step}
          aria-label={t.startStep(step, STEPS)}
        >
          <div
            className="h-full rounded-full bg-brand transition-[width] duration-300 motion-reduce:transition-none"
            style={{ width: `${(step / STEPS) * 100}%` }}
          />
        </div>
      </div>
    </div>
  )
}

function WizardHeading({ title, body, center }: { title: string; body: string; center?: boolean }) {
  return (
    <header className={cn('mt-10 mb-8', center && 'text-center')}>
      <h1 className="text-[1.875rem] leading-tight font-semibold tracking-[-0.03em] text-balance">{title}</h1>
      <p className="mt-2 text-muted-foreground">{body}</p>
    </header>
  )
}

/** Where reading the CV uploaded on the CV step stands: its status (null before one), and whether it is slow. */
export type CvReading = { status: ReadingStatus | null; slow: boolean }

export function GuidedStart({
  draft,
  latestCv,
  reading,
  onUploaded,
  onDone,
}: {
  draft: ProfileDraft
  /** The newest uploaded CV before this one, if any (so a first CV becomes the default). */
  latestCv: UploadedResume | null
  reading: CvReading
  /** A CV was uploaded on the CV step: watch it being read. */
  onUploaded: (id: string) => void
  onDone: (completed?: boolean) => void
}) {
  const t = useT().profile
  const me = useMe()
  const [step, setStep] = useState(() =>
    new URLSearchParams(window.location.search).get('manual') === '1' ? JOBS : CV,
  )
  const { doc: p, update } = draft
  // The account's email is the obvious one to apply with.
  const email = p.identity.email || me.email
  const [job, setJob] = useState<WorkEntry>(
    () => p.work[0] ?? { id: uid(), company: '', title: '', isCurrent: true, skills: [], highlights: [] },
  )
  // A CV read meanwhile: its latest job fills the work step, unless they typed one.
  useEffect(() => {
    const read = p.work[0]
    if (read) setJob((j) => (j.title.trim() || j.company.trim() ? j : read))
  }, [draft.generation])
  const [needCountry, setNeedCountry] = useState(false)
  const country = p.jobSearch?.country
  // Start from where the browser's time zone says they are; they see it and can change it.
  useEffect(() => {
    const guess = guessedCountry()
    if (guess)
      update((d) =>
        d.jobSearch?.country ? d : { ...d, jobSearch: { categories: [], ...d.jobSearch, country: guess } },
      )
  }, []) // once, when the steps open
  const setIdentity = (patch: Partial<typeof p.identity>) =>
    update((d) => ({ ...d, identity: { ...d.identity, email, ...patch } }))

  // Saving while we still read the CV would race its own save: wait for it, unless it is slow.
  const waitForCv = reading.status === 'learning' && !reading.slow

  const finish = async () => {
    const saved = await draft.save((d) => ({
      ...d,
      // The country they live in is where they live: fill it in for forms that ask.
      identity: {
        ...d.identity,
        email: d.identity.email || me.email,
        country: d.identity.country || d.jobSearch?.country,
      },
      work: job.title.trim() || job.company.trim() ? [job, ...d.work.filter((w) => w.id !== job.id)] : d.work,
    }))
    if (saved) onDone(true)
  }

  const titles = {
    [CV]: [t.startCvTitle, t.startCvBody],
    [JOBS]: [t.startJobsTitle, t.startJobsBody],
    [ABOUT]: [t.startAboutTitle, t.startAboutBody],
    [WORK]: [t.startWorkTitle, t.startWorkBody],
  } as Record<number, readonly [string, string]>
  const [title, body] = titles[step]!
  const noCvYet = step === CV && reading.status === null

  return (
    <WizardFrame step={step}>
      <WizardHeading title={title} body={body} />
      <form
        className="grid gap-5"
        onSubmit={(e) => {
          e.preventDefault()
          if (step === JOBS && !country) return setNeedCountry(true)
          if (step < STEPS) setStep(step + 1)
          else if (!waitForCv) void finish()
        }}
      >
        <>
          {step === CV && <CvStep latestCv={latestCv} reading={reading} onUploaded={onUploaded} />}
          {step === JOBS && <JobSearchFields p={p} update={update} tiles />}
          {step === JOBS && needCountry && !country && (
            <p role="alert" className="text-sm text-destructive">
              {t.liveInRequired}
            </p>
          )}
          {step === ABOUT && (
            <div className="grid gap-4 sm:grid-cols-2">
              <TextField
                label={t.firstName}
                autoFocus
                value={p.identity.firstName}
                onChange={(firstName) => setIdentity({ firstName })}
              />
              <TextField
                label={t.lastName}
                value={p.identity.lastName}
                onChange={(lastName) => setIdentity({ lastName })}
              />
              <TextField label={t.email} type="email" value={email} onChange={(v) => setIdentity({ email: v })} />
              <TextField
                label={t.phone}
                type="tel"
                placeholder="+92 300 1234567"
                value={p.identity.phone}
                onChange={(phone) => setIdentity({ phone })}
              />
              <TextField
                label={t.location}
                className="sm:col-span-2"
                placeholder={t.locationPlaceholder}
                value={p.identity.location}
                onChange={(location) => setIdentity({ location })}
              />
              <TextField
                label={t.headline}
                className="sm:col-span-2"
                placeholder={t.headlinePlaceholder}
                value={p.headline}
                onChange={(headline) => update((d) => ({ ...d, headline }))}
              />
            </div>
          )}
          {step === WORK && <WorkBasics entry={job} onChange={setJob} autoFocus />}
          {step === WORK && waitForCv && (
            <p role="status" className="flex items-center gap-3 text-sm text-muted-foreground">
              <Mascot mood="thinking" className="size-8" />
              {t.startCvStillReading}
            </p>
          )}
          <InlineError error={draft.error} />
        </>
        <div className="mt-5 flex flex-wrap items-center gap-2">
          {step > CV && (
            <Button type="button" variant="outline" size="lg" className="h-11 px-4" onClick={() => setStep(step - 1)}>
              <ArrowLeftIcon />
              {t.startBack}
            </Button>
          )}
          <Button
            type="submit"
            size="lg"
            variant={noCvYet ? 'outline' : 'default'}
            className="h-11 min-w-32 px-5"
            disabled={draft.saving || (step === WORK && waitForCv)}
          >
            {draft.saving && <Spinner />}
            {noCvYet ? t.startCvSelf : step < STEPS ? t.startNext : t.startFinish}
          </Button>
          <Button type="button" variant="link" className="ml-auto text-muted-foreground" onClick={() => onDone()}>
            {t.startSkip}
          </Button>
        </div>
      </form>
    </WizardFrame>
  )
}

/** The CV step's body: the upload, then how reading it goes. */
function CvStep({
  latestCv,
  reading,
  onUploaded,
}: {
  latestCv: UploadedResume | null
  reading: CvReading
  onUploaded: (id: string) => void
}) {
  const t = useT()
  const upload = useCvUpload()
  const input = useRef<HTMLInputElement>(null)
  const [problem, setProblem] = useState<string | null>(null)

  const pick = async (file: File) => {
    setProblem(null)
    const wrong = cvFileProblem(file)
    if (wrong) return setProblem(t.errors[wrong])
    try {
      // Their first CV is their default, as on the CVs page.
      const { page } = await upload.upload(file, latestCv === null)
      const cv = (page.props as { cv?: UploadedResume | null }).cv
      if (cv) onUploaded(cv.id)
    } catch (e) {
      setProblem(errorMessage(t, e))
    }
  }

  const note = {
    learning: reading.slow ? t.profile.startCvSlow : t.profile.startCvReading,
    pending: t.profile.startCvLater,
    done: t.profile.startCvDone,
    failed: t.profile.startCvFailed,
  }
  return (
    <div className="flex flex-col items-start gap-4 rounded-xl border border-dashed px-6 py-6">
      <input
        ref={input}
        type="file"
        accept="application/pdf,.pdf"
        className="hidden"
        onChange={(e) => {
          const file = e.target.files?.[0]
          e.target.value = ''
          if (file) void pick(file)
        }}
      />
      {reading.status === null ? (
        <>
          <div className="flex items-center gap-3">
            <Mascot mood={upload.isPending ? 'thinking' : problem ? 'concerned' : 'wink'} />
            <p className="text-sm text-muted-foreground">{t.profile.startCvHint}</p>
          </div>
          <Button
            type="button"
            size="lg"
            className="h-11"
            onClick={() => input.current?.click()}
            disabled={upload.isPending}
          >
            {upload.isPending ? <Spinner /> : <UploadIcon />}
            {t.profile.startCvUpload}
          </Button>
        </>
      ) : (
        <p role="status" className={cn('flex items-center gap-3', reading.status === 'failed' && 'text-warning')}>
          <Mascot mood={readingMood(reading.status, reading.slow)} />
          {note[reading.status]}
        </p>
      )}
      {problem && (
        <p role="alert" className="text-sm text-destructive">
          {problem}
        </p>
      )}
    </div>
  )
}
