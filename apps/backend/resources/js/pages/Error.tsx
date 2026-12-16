// Every error page the server renders (inertia.Middleware ErrorPage): not found, too many pages too fast (a guest
// on the job board, limits.Guests; Retry-After says when), a guest's search that took too long, or something broke.
import { Logo } from '@/components/app/logo'
import { useT } from '@/i18n'
import { useMaybeMe, useSignInHref } from '@/lib/me'

// code: set only by pages that render this one themselves (TOO_SLOW, handlers/jobpages Show); the framework's
// error page carries the status alone.
export default function Error({ error }: { error: { status: number; message?: string; code?: string } }) {
  const t = useT()
  const signIn = useSignInHref()
  const guest = !useMaybeMe()
  const notFound = error.status === 404
  const tooSlow = error.code === 'TOO_SLOW'
  const body = notFound
    ? t.notFound.body
    : error.status === 403
      ? t.errors.FORBIDDEN
      : error.status === 429
        ? t.errors.tooManyPages
        : tooSlow
          ? t.errors.tooSlow
          : t.errors.generic
  // Back to the board for a guest (their home) and after a slow search.
  const toJobs = guest || tooSlow
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-4 bg-background px-6 text-center">
      <Logo />
      <h1 className="mt-6 text-2xl font-semibold">{notFound ? t.notFound.title : error.status}</h1>
      <p className="max-w-sm text-muted-foreground">{body}</p>
      {error.status === 429 && guest ? (
        <a href={signIn} className="text-sm font-medium text-brand-strong hover:underline">
          {t.nav.signIn}
        </a>
      ) : (
        <a href={toJobs ? '/' : '/app'} className="text-sm font-medium text-brand-strong hover:underline">
          {toJobs ? t.jobs.back : t.notFound.back}
        </a>
      )}
    </main>
  )
}
