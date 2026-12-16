import { Link } from '@inertiajs/react'
import { UploadIcon, XIcon } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { cvFileProblem, readingMood, useCvUpload } from '@/components/app/cv'
import { MascotCard } from '@/components/app/logo'
import { Spinner } from '@/components/app/page'
import { ShellSidebar } from '@/components/app/shell-slots'
import { Button } from '@/components/ui/button'
import { useT } from '@/i18n'
import { errorMessage } from '@/lib/actions'
import { pageHref } from '@/lib/me'
import { useReloadWhile } from '@/lib/reload'
import type { ReadingStatus } from '@/types/account'

export type MatchSetup = '' | 'first' | 'upload' | ReadingStatus

/** Only the board asks for this state. Keep upload and polling alive if the phone drawer closes. */
export function MatchPrompt({
  state,
  userId,
  forYou,
  onReady,
}: {
  state: MatchSetup
  userId: string
  forYou: boolean
  onReady: () => void
}) {
  const t = useT()
  const storageKey = 'lazyhundred.match-prompt.' + userId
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
  const upload = useCvUpload()
  const [problem, setProblem] = useState('')
  const { slow } = useReloadWhile(state === 'learning', ['matchSetup'])
  const previous = useRef(state)
  useEffect(() => {
    // A newly readable profile changes the ranking. Don't change a different sort or a typed search.
    if (previous.current === 'learning' && !state && forYou) {
      onReady()
    }
    previous.current = state
  }, [state, forYou, onReady])

  async function pick(file: File) {
    const wrong = cvFileProblem(file)
    if (wrong) return setProblem(t.errors[wrong])
    setProblem('')
    try {
      await upload.upload(file, state === 'first')
    } catch (error) {
      setProblem(errorMessage(t, error))
    }
  }

  if (!state || hidden) return null
  const reading = state === 'learning' || state === 'pending'
  const idleMood = state === 'first' || state === 'upload' || state === 'done' ? 'wink' : readingMood(state, slow)
  const mood = upload.isPending ? 'thinking' : problem ? 'concerned' : idleMood
  const message = {
    first: t.profile.matchHint,
    upload: t.profile.matchHint,
    learning: slow ? t.profile.startCvSlow : t.cvs.readLearning,
    pending: t.cvs.readPending,
    failed: t.cvs.readFailed,
    done: t.profile.matchManual,
  }[state]
  return (
    <ShellSidebar>
      <MascotCard mood={mood}>
        <Button
          size="icon-sm"
          variant="ghost"
          aria-label={t.common.close}
          className="absolute right-1 top-1 text-muted-foreground"
          onClick={dismiss}
        >
          <XIcon />
        </Button>
        <p className="text-[0.9375rem] leading-snug font-semibold text-balance">{t.profile.matchTitle}</p>
        <p role="status" className="mt-1.5 text-xs leading-relaxed text-muted-foreground text-pretty">
          {message}
        </p>
        {!reading && state !== 'done' && (
          <>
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
            <Button
              variant="brand"
              size="lg"
              className="mt-3 w-full"
              disabled={upload.isPending}
              onClick={() => input.current?.click()}
            >
              {upload.isPending ? <Spinner /> : <UploadIcon />}
              {t.profile.startCvUpload}
            </Button>
            {problem && (
              <p role="alert" className="mt-2 text-xs text-destructive">
                {problem}
              </p>
            )}
          </>
        )}
        <Link
          href={pageHref(reading ? '/cvs' : '/profile?manual=1')}
          className="mt-2 inline-flex min-h-7 items-center rounded-md text-xs font-medium text-brand-strong hover:underline focus-ring"
        >
          {reading ? t.nav.cvs : t.profile.startCvSelf}
        </Link>
      </MascotCard>
    </ShellSidebar>
  )
}
