import { Link, router } from '@inertiajs/react'
import { FileTextIcon, PenLineIcon, UploadIcon } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { CvReadNote, cvFileProblem, useCvUpload } from '@/components/app/cv'
import { InlineError, Spinner } from '@/components/app/page'
import { SignInForm, type SignInProvider } from '@/components/app/sign-in-form'
import { Button, buttonVariants } from '@/components/ui/button'
import { useT } from '@/i18n'
import { pageHref, useMaybeMe } from '@/lib/me'
import { useReloadWhile } from '@/lib/reload'
import type { UploadedResume } from '@/types/account'

/** A picked PDF lives only in this tab. OAuth runs in a separate tab so the file never needs temporary storage. */
export function Start({
  providers,
  template,
  returnTo,
  file,
  setFile,
  upload,
  ready,
}: {
  providers: SignInProvider[]
  template?: string
  returnTo: string
  file: File | null
  setFile: (file: File | null) => void
  upload?: UploadedResume | null
  ready: boolean
}) {
  const t = useT()
  const me = useMaybeMe()
  const input = useRef<HTMLInputElement>(null)
  const [manual, setManual] = useState(false)
  const [problem, setProblem] = useState('')
  const [sent, setSent] = useState(false)
  const save = useCvUpload()
  const profileHref = pageHref('/profile?manual=1&cv=' + (template ?? 'new'))
  const reading = upload?.status === 'learning'
  const { slow } = useReloadWhile(reading, ['upload', 'profile'])

  useEffect(() => {
    if (me || !file) return
    // Refresh the session when the provider tab hands focus back. A guest
    // may have signed in to an existing account, so never auto-upload.
    const check = () => router.get(returnTo, {}, { preserveState: true, replace: true, preserveScroll: true })
    window.addEventListener('focus', check)
    return () => window.removeEventListener('focus', check)
  }, [file, me, returnTo])

  const signIn = !me && (manual || !!file)
  return (
    <div className="grid min-w-0 gap-3">
      <input
        ref={input}
        type="file"
        accept="application/pdf,.pdf"
        className="hidden"
        onChange={(e) => {
          const pdf = e.target.files?.[0]
          e.target.value = ''
          if (!pdf) return
          const issue = cvFileProblem(pdf)
          setProblem(issue ? t.errors[issue] : '')
          if (!issue) {
            setFile(pdf)
            setSent(false)
          }
        }}
      />
      {file ? (
        <div className="grid min-w-0 gap-3">
          <div className="flex min-w-0 items-center gap-2 rounded-xl border bg-background p-3 text-sm">
            <FileTextIcon className="size-4 shrink-0 text-brand" aria-hidden="true" />
            <span className="min-w-0 flex-1 truncate">{file.name}</span>
            <Button
              variant="ghost"
              size="sm"
              disabled={save.isPending}
              onClick={() => {
                setFile(null)
                save.reset()
              }}
            >
              {t.profile.remove}
            </Button>
          </div>
          {me && (
            <>
              <p className="break-words text-sm">
                {t.cvs.importNote} <strong>{me.email}</strong>
              </p>
              <Button
                className="w-fit"
                disabled={save.isPending}
                onClick={async () => {
                  try {
                    await save.upload(file, false)
                    setSent(true)
                    setFile(null)
                  } catch {
                    // useCvUpload exposes the server error below.
                  }
                }}
              >
                {save.isPending && <Spinner />}
                {t.cvs.upload}
              </Button>
              <InlineError error={save.error} />
            </>
          )}
        </div>
      ) : (
        !manual && (
          <>
            {(sent || reading) && upload && <CvReadNote {...upload} profileHref={profileHref} />}
            {slow && <p className="text-sm text-muted-foreground">{t.profile.startCvSlow}</p>}
            {(!reading || slow) && (
              <div className="flex flex-wrap gap-2">
                <Button size="lg" variant={ready ? 'outline' : 'default'} onClick={() => input.current?.click()}>
                  <UploadIcon />
                  {t.cvs.upload}
                </Button>
                {!ready &&
                  (me ? (
                    <Link className={buttonVariants({ variant: 'outline', size: 'lg' })} href={profileHref}>
                      <PenLineIcon />
                      {t.profile.startCvSelf}
                    </Link>
                  ) : (
                    <Button variant="outline" size="lg" onClick={() => setManual(true)}>
                      <PenLineIcon />
                      {t.profile.startCvSelf}
                    </Button>
                  ))}
              </div>
            )}
            {!me && <p className="text-sm text-muted-foreground">{t.cvs.accountRequired}</p>}
          </>
        )
      )}
      {problem && (
        <p role="alert" className="text-sm text-destructive">
          {problem}
        </p>
      )}
      {signIn && (
        <div className="max-w-md">
          <SignInForm
            providers={providers}
            newTab={!!file}
            to={file ? pageHref('/cvs/new?connected=1') : profileHref}
            heading={
              <div className="space-y-2">
                <h2 className="font-semibold">{t.cvs.accountRequired}</h2>
                <p className="text-sm text-muted-foreground">{t.cvs.accountNote}</p>
                {file && <p className="text-sm text-muted-foreground">{t.cvs.fileNote}</p>}
              </div>
            }
          />
          {manual && (
            <Button className="mt-2" variant="link" onClick={() => setManual(false)}>
              {t.cvs.back}
            </Button>
          )}
        </div>
      )}
    </div>
  )
}
