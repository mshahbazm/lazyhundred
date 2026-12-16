import { usePage } from '@inertiajs/react'
import { UploadIcon, XIcon } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { cvFileProblem, readingMood, useCvUpload } from '@/components/app/cv'
import { Mascot } from '@/components/app/logo'
import { Spinner } from '@/components/app/page'
import type { SignInProvider } from '@/components/app/sign-in-form'
import { SelectedPdf } from '@/components/cvs/start'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { useT } from '@/i18n'
import { errorMessage } from '@/lib/actions'
import { useMaybeMe } from '@/lib/me'
import { useReloadWhile } from '@/lib/reload'
import type { ReadingStatus } from '@/types/account'

export type MatchSetup = '' | 'first' | 'upload' | ReadingStatus

/** Keep the file here, outside the per-account prompt, across the guest → signed-in transition. */
export function MatchPrompt({
  state,
  providers,
  forYou,
  onReady,
}: {
  state: MatchSetup
  providers: SignInProvider[]
  forYou: boolean
  onReady: () => void
}) {
  const t = useT()
  const me = useMaybeMe()
  const { url } = usePage()
  const [file, setFile] = useState<File | null>(null)
  const upload = useCvUpload()
  const { slow } = useReloadWhile(state === 'learning', ['matchSetup'])
  const previous = useRef(state)
  useEffect(() => {
    // Refresh only a profile-ordered list. Never interrupt a search or change an explicit sort.
    if (previous.current === 'learning' && !state && forYou) onReady()
    previous.current = state
  }, [state, forYou, onReady])

  return (
    <>
      {(!me || state) && (
        <Invitation
          key={me?.id ?? 'guest'}
          state={me ? state : 'first'}
          slow={slow}
          busy={upload.isPending}
          pick={async (pdf) => {
            if (me) await upload.upload(pdf, false)
            else setFile(pdf)
          }}
        />
      )}
      {file && (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open && !upload.isPending) {
              setFile(null)
              upload.reset()
            }
          }}
        >
          <DialogContent className="max-h-[calc(100dvh-2rem)] grid-cols-1 overflow-y-auto sm:max-w-md">
            <DialogHeader className="pr-6">
              <DialogTitle>{t.profile.matchTitle}</DialogTitle>
            </DialogHeader>
            <SelectedPdf
              providers={providers}
              signInHeading={t.profile.matchSignIn}
              returnTo={url}
              file={file}
              save={upload}
              onRemove={() => setFile(null)}
              onUploaded={() => setFile(null)}
            />
          </DialogContent>
        </Dialog>
      )}
    </>
  )
}

function Invitation({
  state,
  slow,
  busy,
  pick,
}: {
  state: MatchSetup
  slow: boolean
  busy: boolean
  pick: (file: File) => Promise<void>
}) {
  const t = useT()
  const me = useMaybeMe()
  const storageKey = 'lazyhundred.match-prompt.' + (me?.id ?? 'guest')
  const [hidden, setHidden] = useState(() => {
    try {
      return localStorage.getItem(storageKey) === 'dismissed'
    } catch {
      return false
    }
  })
  function dismiss() {
    setHidden(true)
    try {
      localStorage.setItem(storageKey, 'dismissed')
    } catch {
      // Storage blocked. It still stays closed while this page is open.
    }
  }
  const input = useRef<HTMLInputElement>(null)
  const [problem, setProblem] = useState('')
  async function choose(file: File) {
    const wrong = cvFileProblem(file)
    if (wrong) return setProblem(t.errors[wrong])
    setProblem('')
    try {
      await pick(file)
    } catch (error) {
      setProblem(errorMessage(t, error))
    }
  }

  if (!state || hidden) return null
  const reading = state === 'learning' || state === 'pending'
  const retry = state === 'failed' || state === 'done'
  const mood = busy ? 'thinking' : problem || retry ? 'concerned' : reading ? readingMood(state, slow) : 'wink'
  const message = reading
    ? state === 'pending'
      ? t.cvs.readPending
      : slow
        ? t.profile.startCvSlow
        : t.cvs.readLearning
    : retry
      ? t.profile.matchRetry
      : t.profile.matchHint

  return (
    <section className="@container relative rounded-2xl border border-brand/20 bg-brand-wash">
      <Button
        size="icon-sm"
        variant="ghost"
        aria-label={t.common.close}
        className="absolute top-1.5 right-1.5 text-muted-foreground"
        onClick={dismiss}
      >
        <XIcon />
      </Button>
      <div className="grid grid-cols-[2.25rem_minmax(0,1fr)] items-center gap-x-2.5 gap-y-2 px-4 py-3.5 @2xl:grid-cols-[3.25rem_minmax(0,1fr)_auto] @2xl:gap-x-4 @2xl:py-5 @2xl:pr-11 @2xl:pl-5">
        <Mascot mood={mood} className="size-7 justify-self-center @2xl:size-10" />
        <div role="status" className="contents @2xl:block">
          <h2 className="pr-5 text-[1.0625rem] leading-snug tracking-tight @2xl:pr-0 @2xl:text-[1.1875rem]">
            {reading ? t.profile.matchReading : t.profile.matchTitle}
          </h2>
          <p className="col-span-full max-w-[52ch] text-sm leading-relaxed text-muted-foreground @2xl:mt-1">
            {message}
          </p>
        </div>
        {!reading && (
          <>
            <input
              ref={input}
              type="file"
              accept="application/pdf,.pdf"
              className="hidden"
              onChange={(e) => {
                const pdf = e.target.files?.[0]
                e.target.value = ''
                if (pdf) void choose(pdf)
              }}
            />
            <Button
              variant="brand"
              size="lg"
              className="col-span-full mt-1 h-10 justify-self-start px-4 @2xl:col-auto @2xl:mt-0"
              disabled={busy}
              onClick={() => input.current?.click()}
            >
              {busy ? <Spinner /> : <UploadIcon />}
              {retry ? t.profile.startCvUpload : t.profile.matchAction}
            </Button>
          </>
        )}
        {problem && (
          <p role="alert" className="col-span-full text-sm text-destructive">
            {problem}
          </p>
        )}
      </div>
    </section>
  )
}
